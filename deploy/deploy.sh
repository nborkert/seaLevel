#!/usr/bin/env bash
# Deploy Sea Level to Cloud Run, in place of First Paycheck Planner. It keeps the
# service name first-paycheck, so the URL, log exclusion and kill switch still apply.
#
# Usage (from anywhere):
#   PROJECT_ID=my-project RUNTIME_SA=fpp-runtime@my-project.iam.gserviceaccount.com deploy/deploy.sh
#
# Optional:
#   BUILD_SA=fpp-build@my-project.iam.gserviceaccount.com
#       run Cloud Build as this dedicated account instead of the project's
#       default build account (which on newer projects is the Compute Engine
#       default account, and doesn't exist until the Compute Engine API is on).
#       Used only when MODE=build.
#
# Modes:
#   MODE=build  (default) build with Cloud Build via deploy/cloudbuild.yaml, push, deploy
#   MODE=image  deploy an existing image: IMAGE=us-central1-docker.pkg.dev/.../first-paycheck:tag
#
# Every run also makes sure the Cloud Logging exclusion that keeps Cloud
# Run's request log (full URLs, which contain users' numbers) out of
# storage exists. It is required, not optional: the deploy fails if the
# exclusion can't be created. See deploy/README.md for the one-time setup.
set -euo pipefail

: "${PROJECT_ID:?set PROJECT_ID}"
: "${RUNTIME_SA:?set RUNTIME_SA (dedicated runtime service account email)}"
REGION="${REGION:-us-central1}"
REPO="${REPO:-web}"
SERVICE="${SERVICE:-first-paycheck}"
MODE="${MODE:-build}"

# Validate inputs before they reach gcloud. Substitutions are split on
# commas, so a stray "," in a value could inject another substitution.
die() { echo "deploy.sh: $*" >&2; exit 2; }
[[ $PROJECT_ID =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]$ ]] || die "PROJECT_ID is not a valid project id: $PROJECT_ID"
[[ $RUNTIME_SA =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]@[a-z][a-z0-9-]{4,28}[a-z0-9]\.iam\.gserviceaccount\.com$ ]] ||
  die "RUNTIME_SA must be a user-managed service account email (NAME@PROJECT.iam.gserviceaccount.com), not the default compute account"
BUILD_SA="${BUILD_SA:-}"
if [[ -n $BUILD_SA ]]; then
  [[ $BUILD_SA =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]@[a-z][a-z0-9-]{4,28}[a-z0-9]\.iam\.gserviceaccount\.com$ ]] ||
    die "BUILD_SA must be a user-managed service account email (NAME@PROJECT.iam.gserviceaccount.com)"
  [[ $BUILD_SA != "$RUNTIME_SA" ]] || die "BUILD_SA must not be the runtime account: the runtime account has no roles"
fi
for v in REGION REPO SERVICE; do
  [[ ${!v} =~ ^[a-z][a-z0-9-]{0,48}[a-z0-9]$ ]] || die "$v must match ^[a-z][a-z0-9-]*[a-z0-9]$: ${!v}"
done
case "$MODE" in build|image) ;; *) die "unknown MODE=$MODE (use build or image)" ;; esac
if [[ $MODE == image ]]; then
  : "${IMAGE:?set IMAGE when MODE=image}"
  [[ $IMAGE =~ ^[a-z0-9.-]+(:[0-9]+)?/[A-Za-z0-9._/-]+(:[A-Za-z0-9._-]+)?(@sha256:[0-9a-f]{64})?$ ]] || die "IMAGE does not look like an image reference: $IMAGE"
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# --- Required: keep full request URLs out of Cloud Logging (SEC-M1). ------
# Idempotent: created once, left alone on later runs.
EXCLUSION="no-request-urls-${SERVICE}"
FILTER="resource.type=\"cloud_run_revision\" AND log_id(\"run.googleapis.com/requests\") AND resource.labels.service_name=\"${SERVICE}\""
ensure_log_exclusion() {
  local names
  names="$(gcloud logging sinks describe _Default --project="$PROJECT_ID" --format='value(exclusions[].name)')" ||
    die "can't read the _Default log sink (need roles/logging.configWriter)"
  if tr ';,' '\n\n' <<<"$names" | grep -qx "$EXCLUSION"; then
    echo "Log exclusion $EXCLUSION already present."
    return
  fi
  gcloud logging sinks update _Default --project="$PROJECT_ID" \
    --add-exclusion="name=${EXCLUSION},description=Drop Cloud Run request logs (URLs hold user numbers),filter=${FILTER}" ||
    die "couldn't create log exclusion $EXCLUSION; not deploying"
  echo "Created log exclusion $EXCLUSION."
}
# Before the deploy, so no request is ever logged with its query string.
ensure_log_exclusion

COMMON_FLAGS=(
  --project="$PROJECT_ID"
  --region="$REGION"
  --platform=managed
  --service-account="$RUNTIME_SA"
  --allow-unauthenticated
  --min-instances=0
  --max-instances=3
  --cpu=1
  --memory=256Mi
  --concurrency=80
  --cpu-throttling
  --timeout=30s
  --ingress=all
  --execution-environment=gen1
  --port=8080
)

case "$MODE" in
  build)
    BUILD_FLAGS=()
    # cloudbuild.yaml already sets logging: CLOUD_LOGGING_ONLY, which a
    # user-specified build account requires.
    [[ -n $BUILD_SA ]] && BUILD_FLAGS+=(--service-account="projects/${PROJECT_ID}/serviceAccounts/${BUILD_SA}")
    gcloud builds submit "$ROOT" \
      --project="$PROJECT_ID" \
      --config=deploy/cloudbuild.yaml \
      ${BUILD_FLAGS[@]+"${BUILD_FLAGS[@]}"} \
      --substitutions="_REGION=$REGION,_REPO=$REPO,_SERVICE=$SERVICE,_RUNTIME_SA=$RUNTIME_SA"
    ;;
  image)
    gcloud run deploy "$SERVICE" --image="$IMAGE" "${COMMON_FLAGS[@]}"
    ;;
esac

URL="$(gcloud run services describe "$SERVICE" --project="$PROJECT_ID" --region="$REGION" --format='value(status.url)')"
echo "Deployed: $URL"
# /health, not /healthz: Cloud Run's front end reserves some paths ending in "z".
if command -v curl >/dev/null 2>&1; then
  if curl -fsS --max-time 20 "$URL/health" >/dev/null; then
    echo "Health check passed."
  else
    echo "Warning: health check at $URL/health failed; the deploy itself succeeded." >&2
  fi
fi
