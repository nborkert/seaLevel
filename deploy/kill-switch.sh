#!/usr/bin/env bash
# Emergency cost stop for First Paycheck Planner (SEC-M2).
#
# Takes the service off the public internet by removing the allUsers
# invoker binding. Google's front end then answers every request with a
# small 403 before it reaches an instance, so there is no CPU time and only
# a few hundred bytes of egress per request. Run it when the budget alert
# fires (or wire it to the budget's Pub/Sub topic; see deploy/README.md).
#
#   PROJECT_ID=my-project deploy/kill-switch.sh          # stop public traffic
#   PROJECT_ID=my-project deploy/kill-switch.sh restore  # make it public again
set -euo pipefail

: "${PROJECT_ID:?set PROJECT_ID}"
REGION="${REGION:-us-central1}"
SERVICE="${SERVICE:-first-paycheck}"
die() { echo "kill-switch.sh: $*" >&2; exit 2; }
[[ $PROJECT_ID =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]$ ]] || die "invalid PROJECT_ID"
for v in REGION SERVICE; do
  [[ ${!v} =~ ^[a-z][a-z0-9-]{0,48}[a-z0-9]$ ]] || die "invalid $v"
done

case "${1:-stop}" in
  stop)
    gcloud run services remove-iam-policy-binding "$SERVICE" --project="$PROJECT_ID" --region="$REGION" \
      --member=allUsers --role=roles/run.invoker
    gcloud run services update "$SERVICE" --project="$PROJECT_ID" --region="$REGION" --max-instances=1
    echo "Public access removed and max instances set to 1. Run '$0 restore' to undo."
    ;;
  restore)
    gcloud run services add-iam-policy-binding "$SERVICE" --project="$PROJECT_ID" --region="$REGION" \
      --member=allUsers --role=roles/run.invoker
    gcloud run services update "$SERVICE" --project="$PROJECT_ID" --region="$REGION" --max-instances=3
    echo "Public access restored."
    ;;
  *) die "usage: $0 [stop|restore]" ;;
esac
