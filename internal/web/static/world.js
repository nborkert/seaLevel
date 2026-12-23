// The painted world: one palette per calculator (the day runs from dawn on the
// first to moonlight on the last) and the shaders that light it. Everything is
// procedural; no images are loaded.
//
// Coordinates are CSS pixels with y measured up from the waterline, so y = 0
// is $0 in every scene. The land reads its height from uData, which holds the
// engine's values in pixels (see scene.js).
window.seaWorld = (() => {
  'use strict';
  const hex = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
  const W = (zen, mid, hor, sun, deep, shal, rock, green, snow, o) => ({
    zen: hex(zen), mid: hex(mid), hor: hex(hor), sun: hex(sun), deep: hex(deep), shal: hex(shal),
    rock: hex(rock), green: hex(green), snow: hex(snow), stars: 0, cloud: 0.5, rain: 0, moon: 0, sunX: 0.8, sunY: 0.3, power: 1, ...o });
  const worlds = {
    snapshot: W('#28507a', '#b9a3a8', '#f0b98a', '#ffdcae', '#07232d', '#3b7f8c', '#6d5a55', '#4d6a4a', '#fff1e2', { power: 0.8, sunX: 0.945, sunY: 0.13, cloud: 0.55 }),
    debts: W('#123f63', '#6aa3b3', '#ffd89c', '#ffe9b5', '#06272f', '#2f8089', '#5d5a60', '#3f6b57', '#fff3e0', { cloud: 0.5 }),
    match: W('#0b4a86', '#3f97cf', '#93c9dd', '#fff6d8', '#042c44', '#1f93ab', '#8a7a62', '#5a7a42', '#e9e0c4', { power: 0.8, sunX: 0.3, sunY: 0.95, cloud: 0.62 }),
    invest: W('#104a69', '#56aab2', '#a9cdb0', '#fff3cf', '#042b30', '#1b8d8f', '#5a6a68', '#3f7a62', '#ffffff', { power: 0.62, sunX: 0.24, sunY: 0.62, cloud: 0.5 }),
    waiting: W('#2a4c66', '#cf9558', '#ffd27c', '#ffe6a3', '#0b262b', '#1d7f78', '#5a6a68', '#3f7a62', '#ffffff', { sunX: 0.2, sunY: 0.34, cloud: 0.55 }),
    emergency: W('#18242c', '#43545a', '#98a7a2', '#dfe8e2', '#09161b', '#2c4c50', '#4a4d4c', '#40594a', '#c4cfca', { sunX: 0.55, sunY: 0.8, cloud: 0.95, rain: 1, power: 0.35 }),
    loans: W('#1c2248', '#a14f6b', '#ff9f5e', '#ffc07d', '#140f22', '#5b4a66', '#4b3f55', '#4d4a58', '#ffd6bd', { sunX: 0.7, sunY: 0.2, cloud: 0.6, stars: 0.25 }),
    baby: W('#040a1c', '#0f2444', '#33566f', '#e9f0ff', '#030814', '#123a52', '#26324a', '#24413f', '#c8d6ee', { sunX: 0.7, sunY: 0.7, cloud: 0.35, stars: 1, moon: 1, power: 0.5 }),
  };

  const vert = `#version 300 es
in vec2 a; void main(){ gl_Position = vec4(a, 0., 1.); }`;

  const frag = `#version 300 es
precision highp float;
uniform vec2 uRes;      // scene size, CSS px
uniform float uPx;      // CSS px per device px
uniform float uWater;   // waterline, px from the bottom
uniform vec4 uPlot;     // x of the first and last sample, height of the scale, front of the voyage
uniform float uT, uSplit;
uniform int uKind, uN;  // 0 falls 1 range 2 mirage 3 currents 4 swell 5 light
uniform vec2 uSun, uTower;
uniform vec3 cZen, cMid, cHor, cSun, cDeep, cShal, cRock, cGreen, cSnow;
uniform float uStars, uCloud, uRain, uMoon, uPower;
uniform vec3 uTint[9];
uniform sampler2D uNoise, uData;
out vec4 frag;

float n1(vec2 p){ vec2 i = floor(p), f = p - i; f = f*f*(3.-2.*f); return texture(uNoise, (i+f+.5)/256.).r; }
vec2 n2(vec2 p){ vec2 i = floor(p), f = p - i; f = f*f*(3.-2.*f); return texture(uNoise, (i+f+.5)/256.).gb; }
const mat2 R = mat2(1.62,1.17,-1.17,1.62);
float fbm(vec2 p){ float a=.5,s=0.; for(int i=0;i<4;i++){ s+=a*n1(p); p=R*p; a*=.5; } return s; }
float hash(vec2 p){ return fract(sin(dot(p, vec2(127.1,311.7)))*43758.5453); }

float crest(int row, float x){
  float u = clamp((x-uPlot.x)/(uPlot.y-uPlot.x), 0., 1.)*1023.;
  int k = int(u);
  return mix(texelFetch(uData, ivec2(k,row), 0).r, texelFetch(uData, ivec2(min(k+1,1023),row), 0).r, u-float(k));
}

// ---------- sky ----------
vec3 sky(vec2 p){
  float H = uRes.y - uWater, h = clamp(p.y/H, 0., 1.);
  vec3 c = mix(cHor, cMid, smoothstep(0.,.42,h));
  c = mix(c, cZen, smoothstep(.22,.95,h));
  vec2 d = (p-uSun)/H; float r = length(d);
  float along = exp(-d.x*d.x*2.2)*exp(-h*4.5);
  c += cSun*(along*.28 + exp(-r*4.2)*.32 + exp(-r*13.)*.5)*uPower;
  float stars = 0.;
  if(uStars>0.){
    vec2 g = p/19.; vec2 id = floor(g); float q = hash(id);
    vec2 o = vec2(hash(id+3.1),hash(id+7.7))*.7+.15;
    float tw = .65+.35*sin(uT*(1.+q*2.)+q*40.);
    stars = smoothstep(.09+.05*q,.0,length(fract(g)-o))*step(.72,q)*tw*smoothstep(.05,.4,h);
    c += vec3(.85,.92,1.)*stars*uStars;
    float band = exp(-pow((p.x*.35-p.y+uRes.y*.12)/170.,2.));
    c += vec3(.16,.2,.32)*band*fbm(p*.011)*uStars*.8;
  }
  float disc = smoothstep(27.,25.2,length(p-uSun));
  if(uMoon>.5){
    float m = fbm(p*.07+4.);
    c = mix(c, vec3(.95,.96,1.)*(.74+.36*m), disc);
  } else c = mix(c, mix(cSun,vec3(1.),.72)*1.15, smoothstep(30.,23.,length(p-uSun))*step(.5,uPower));
  // clouds: a sheet seen in perspective, thinning at the horizon
  float z = 260./(p.y+70.);
  vec2 q = vec2((p.x-uRes.x*.5)*.0042*z, z*1.9) + vec2(uT*.012, uT*.004);
  float w = fbm(q*1.3+7.);
  float f = fbm(q*2.1+w*1.5);
  float cov = smoothstep(.72-uCloud*.36, .98-uCloud*.3, f+.12*w);
  cov *= smoothstep(0.,.16,h)*mix(.6,.92,uCloud)*mix(1.,.62,smoothstep(.5,1.,h));
  float edge = fbm(q*2.1+w*1.5+normalize(uSun-p)*.16);
  float lit = clamp(.5+(f-edge)*3.4,0.,1.)*.75 + .45*exp(-r*2.);
  vec3 cc = mix(mix(cZen,cMid,.8)*1.02, mix(cHor,cSun,.6)*1.04, clamp(lit,0.,1.));
  if(uMoon>.5) cc = mix(cMid*.7, vec3(.42,.5,.62), exp(-r*3.));
  if(uRain>.5) cc = mix(cZen*.7, cHor*.8, clamp(lit*.8,0.,1.));
  c = mix(c, cc, cov);
  // long bars of cloud low over the sea
  float bar = smoothstep(.55,.8, fbm(vec2(p.x*.0016+uT*.004, p.y*.021)))*smoothstep(8.,40.,p.y)*smoothstep(.42,.08,h);
  c = mix(c, mix(cMid*.9, cSun, .35+.4*exp(-r*3.)), bar*.42*uCloud);
  return c;
}

// ---------- relief ----------
// Value noise with exact derivatives (so the light on the rock is smooth).
vec3 nd(vec2 p){
  vec2 i = floor(p), f = p-i, u = f*f*f*(f*(f*6.-15.)+10.), du = 30.*f*f*(f*(f-2.)+1.);
  ivec2 k = ivec2(i)&255;
  float a = texelFetch(uNoise,k,0).r, b = texelFetch(uNoise,(k+ivec2(1,0))&255,0).r, c = texelFetch(uNoise,(k+ivec2(0,1))&255,0).r, d = texelFetch(uNoise,(k+ivec2(1,1))&255,0).r;
  float e = a-b-c+d;
  return vec3(a+(b-a)*u.x+(c-a)*u.y+e*u.x*u.y, du*vec2(b-a+e*u.y, c-a+e*u.x));
}
// Eroded ridges: x is height, yz its slope. Steep ground gathers less detail,
// which is what carves valleys instead of bumps.
vec3 relief(vec2 p, float s, vec2 f){
  vec2 q = p*f+s*vec2(17.3,9.1), dsum = vec2(0.), g = vec2(0.); float a = .5, r = 0.; mat2 m = mat2(1.);
  for(int i=0;i<6;i++){
    vec3 n = nd(q); vec2 dn = n.yz; float v = n.x;
    if(i<2){ float w = 2.*n.x-1.; float q_ = sqrt(w*w+.035); v = 1.12-q_; dn = -2.*w/q_*n.yz; }
    dsum += dn*a*.9; float k = a/(1.+dot(dsum,dsum)*.9);
    r += v*k; g += k*(dn*m);
    q = mat2(1.6,1.2,-1.2,1.6)*q; m = mat2(1.6,1.2,-1.2,1.6)*m; a *= .5;
  }
  return vec3(r, g);
}
vec3 ground(vec2 p, float c, int layer, float below, vec3 tint, float cliff){
  float d = c-p.y, s = float(layer);
  vec3 r = cliff>.5 ? relief(p,s,vec2(.021,.0052)) : relief(p,s,vec2(.0088,.0062));
  float slope = (crest(layer,p.x+6.)-crest(layer,p.x-6.))/12.;
  vec2 g = r.yz*(cliff>.5?vec2(.75,.9):vec2(.95,.8));
  float strata = 0.;
  if(cliff>.5){ vec3 b = nd(vec2(p.x*.006+3., p.y*.085+n1(p*.02)*1.5)); strata = b.x; g.y += b.z*.42; }
  vec3 N = normalize(vec3(-g.x*1.5-slope*.3, -g.y*1.5+.34, 1.));
  vec2 to = vec2(uSun.x-p.x, max(uSun.y-p.y,30.)+60.);
  vec3 L = normalize(vec3(to/(length(to)+260.)*1.5, .62));
  float dif = max(dot(N,L),0.), top = p.y/max(uPlot.z,1.);
  float h = clamp(r.x*1.05,0.,1.);
  vec3 alb = mix(cRock*.55, cRock*1.3, h);
  if(cliff>.5) alb *= .78+.45*strata;
  float flat_ = smoothstep(.55,.9,N.z);
  alb = mix(alb, cGreen*(.6+.7*h), smoothstep(.62,.12,top+(h-.5)*.45)*flat_*(1.-cliff));
  if(uKind==1) alb = mix(alb, cSnow*1.08, smoothstep(.4,.6, top+(h-.5)*.5-d*.0007)*smoothstep(.45,.75,N.z+N.y*.25)*step(uRain,.5));
  if(cliff>.5) alb = mix(alb, cGreen*(.9+.5*h), smoothstep(16.+12.*h,3.,d));
  if(uKind==2||uKind==5) alb = mix(alb, cGreen*(.75+.8*h), smoothstep(90.,6.,d+h*50.-20.));
  alb = mix(alb, tint*(.5+.8*h), .16);
  float ao = mix(.62,1.,smoothstep(.12,.55,h));
  vec3 col = alb*ao*(mix(cZen,cMid,.62)*.72 + cSun*pow(dif,1.25)*1.28*mix(.6,1.,uPower));
  col += cSun*exp(-d/3.)*.2*uPower;                          // lit crest
  float haze = .05+.07*s+.34*exp(-p.y/80.)+.5*below;         // sea mist, and mist lying between ridges
  haze *= mix(1.,.45,uMoon);
  vec3 air = mix(cHor, cMid, .35)+cSun*.12*exp(-abs(p.x-uSun.x)/(uRes.x*.35))*uPower;
  return mix(col, air, clamp(haze,0.,.86));
}
// Rock stands just under the exact crest line: broken ground, never above it.
float jag(float x, float c, float s){ return min(c*.07,11.)*(.55*n1(vec2(x*.045,s*7.+.5))+.3*n1(vec2(x*.12,s*3.+9.5))+.15*n1(vec2(x*.31,s+4.5))); }

// ---------- the money, as landscape ----------
vec4 land(vec2 p){
  if(uKind==3) return vec4(0.);
  float ty = p.y;
  if(uKind==0){
    float c = crest(0,p.x), t = uT;
    // water: everything under the lip upstream but over the ledge here
    float up = c, run = 0.;
    for(int i=1;i<=11;i++){ float k = float(i)*2.4; float u = crest(0,p.x-k); if(u>up+2.){ up=max(up,u); run=k; } if(up>c+2.&&u<=up-1.) break; }
    if(p.y<c){
      float d = c-p.y;
      vec3 g = ground(p,c,0,0.,cRock,1.);
      float film = smoothstep(7.,3.,d);
      vec3 wc = mix(cShal, mix(cHor,vec3(1.),.45), .55+.45*n1(vec2(p.x*.05-t*3.2, d*.4)));
      g = mix(g, wc, film*.92);
      float mist = up>c+3. ? exp(-d/26.)*.5 : 0.;
      return vec4(mix(g, vec3(1.), mist*n1(p*.05+vec2(0.,-t))), 1.);
    }
    if(p.y<up && p.y>(uSplit>.5?-900.:-6.)){
      float fall = up-p.y, drop = max(up-c,1.);
      float reach = 5.+min(17.,3.+drop*.12)*sqrt(clamp(fall/drop,0.,1.));    // arcs away from the lip
      float lip = 1e3; for(int i=0;i<11;i++){ if(crest(0,p.x-float(i)*2.4)>c+2.){ lip=float(i)*2.4; break; } }
      if(lip<=reach){
        float s1 = n1(vec2(p.x*.42, p.y*.018+t*2.3)), s2 = n1(vec2(p.x*.95+9., p.y*.05+t*3.6));
        float white = smoothstep(.2,.85,s1*.7+s2*.45);
        vec3 wc = mix(mix(cShal,cHor,.35), mix(vec3(1.),cHor,.18), white);
        float foot = exp(-(p.y-c)/22.);
        return vec4(mix(wc,vec3(1.),foot*.5), (.74+.26*white)*smoothstep(reach,reach-4.,lip));
      }
    }
    if(up>c+3.) return vec4(vec3(1.), exp(-(p.y-c)/18.)*.0);
    return vec4(0.);
  }
  int hit=-1; float c=0., prev=-99.;
  for(int i=0;i<uN;i++){ c = crest(i,p.x); if(p.y<c-jag(p.x,c,float(i))){ hit=i; break; } prev=max(prev,c); }
  if(uKind==4){
    float rip = (n1(vec2(p.x*.03-uT*.9,uT*.3))-.5)*7.;
    hit=-1; for(int i=0;i<uN;i++){ c = crest(i,p.x); c += rip*smoothstep(2.,40.,c); if(p.y<c){ hit=i; break; } }
    if(hit<0){ return vec4(0.); }
    float d = c-p.y, body = clamp(d/max(c,1.),0.,1.), s = float(hit);
    // threads of foam that follow the face of the swell
    vec2 q = vec2(p.x*.0062-uT*.16+s*5., d*.024);
    q += (n2(q*1.4+uT*.05)-.5)*1.1;
    float th = fbm(q*vec2(1.,2.)); float vein = smoothstep(.035,.0,abs(th-.47))+.6*smoothstep(.02,0.,abs(fbm(q*2.3+4.)-.45));
    vec3 deep = mix(cDeep*1.5, cShal*.55, .5), glass = mix(cShal*1.35, cSun, .33);
    vec3 col = mix(glass, deep, smoothstep(0.,.72,body+(th-.5)*.3));
    col += cSun*exp(-body*5.)*.22*(.5+.8*exp(-abs(p.x-uSun.x)/(uRes.x*.5)));
    col += mix(cHor,vec3(1.),.5)*vein*(.34*(1.-body)+.06);
    float foam = smoothstep(.42,.75, fbm(vec2(p.x*.05-uT*1.1, d*.11+s))+exp(-d/7.)*.5-.12)*exp(-d/15.);
    col = mix(col, vec3(1.,.99,.95), clamp(foam*1.25,0.,.95));
    if(hit==0&&uN>1) col = mix(col, cDeep*1.3, .28);
    return vec4(mix(col, cHor, .18*exp(-p.y/40.)), 1.);
  }
  vec4 o = vec4(0.);
  if(uKind==1||uKind==2){                                    // the ghost: what you'd have, or leave, otherwise
    vec2 g = p; if(uKind==2) g.x += sin(p.y*.11+uT*1.7)*2.5+(n1(vec2(p.y*.09,uT*.8))-.5)*9.;
    float gc = crest(9,g.x);
    if(p.y<gc){
      float d = gc-p.y;
      if(uKind==1){
        vec3 rr = relief(p,11.,vec2(.0074,.0058));
        float lt = clamp(.55+dot(-rr.yz, normalize(uSun-p+vec2(0.,40.)))*.5,0.,1.2);
        vec3 far = mix(mix(cZen,cMid,.62)*.92, mix(cMid,cSun,.38), lt*.72);
        far = mix(far, mix(cHor,cMid,.25), .16+.62*exp(-p.y/75.));
        o = vec4(far, .93*smoothstep(0.,2.,d-jag(p.x,gc,11.)));
      } else {
        float band = .5+.5*sin(p.y*.55+n1(vec2(p.x*.01,uT*.5))*7.+uT*.8);
        vec3 m = mix(vec3(1.), uTint[8]*1.5, .38);
        o = vec4(m, (.2+.17*band+.45*exp(-d/5.))*smoothstep(uPlot.x-60.,uPlot.x+80.,p.x));
      }
    }
  }
  if(hit>=0){
    float mist = prev>-50.&&hit>0 ? exp(-(p.y-prev)/26.) : 0.;
    o = vec4(ground(p,c,hit,mist,uTint[hit],0.),1.);
  }
  return o;
}

vec3 tower(vec2 p, vec3 c){
  vec2 q = p-uTower; float w = mix(8.,5.2,clamp(q.y/52.,0.,1.));
  float body = smoothstep(.8,-.4,abs(q.x)-w)*step(-7.,q.y)*step(q.y,52.);
  vec3 b = mod(floor(q.y/13.),2.)<.5 ? vec3(.92,.9,.85) : vec3(.72,.2,.16);
  c = mix(c, b*(.55+.35*smoothstep(-w,w,q.x)), body);
  float room = step(abs(q.x),4.6)*step(52.,q.y)*step(q.y,61.);
  c = mix(c, vec3(1.,.93,.7), room);
  c = mix(c, vec3(.45,.13,.11), step(61.,q.y)*step(abs(q.x),(70.-q.y)*.75)*step(q.y,70.));
  vec2 l = q-vec2(0.,56.5); float a = uT*.55;
  c += vec3(1.,.9,.62)*(exp(-length(l)/15.)*.85+exp(-length(l)/80.)*.22);
  float dir = cos(a), sx = l.x*sign(dir), reach = abs(dir)*uRes.x*.75+1.;
  float ang = abs(l.y+l.x*.02)/(abs(sx)*.075+3.);
  float beam = step(0.,sx)*smoothstep(1.,.0,ang)*smoothstep(reach,0.,sx)*(.35+.65*abs(dir));
  return c+vec3(1.,.92,.7)*beam*.42;
}

vec3 above(vec2 p){
  vec3 c = sky(p);
  vec4 l = land(p);
  c = mix(c, l.rgb, l.a);
  if(uKind==5&&uTower.x>-900.) c = tower(p,c);
  return c;
}

// ---------- water ----------
vec3 surface(vec2 p){                                        // looking across it
  float dy = -p.y, H = min(uWater,270.);
  float z = 620./(dy+7.);
  vec2 w = vec2((p.x-uRes.x*.5)*z*.0033, z*1.5);
  float near = clamp(dy/90.,0.,1.), rough = mix(1.,1.9,uRain);
  vec2 g = (n2(w*vec2(1.2,1.)+vec2(uT*.25,uT*.55))-.5) + .6*(n2(w*vec2(3.1,2.4)-vec2(uT*.4,-uT*.7))-.5);
  vec2 q = vec2(p.x+g.x*(4.+dy*.42)*rough, dy*1.12+g.y*(3.+dy*.6)*rough);
  vec3 r = above(vec2(q.x, max(q.y,.5)));
  float fres = mix(.86,.3,smoothstep(0.,H*.75,dy));
  vec3 body = mix(cShal*.8, cDeep, smoothstep(0.,H*.62,dy));
  vec3 c = mix(body, r*mix(vec3(1.),cShal*1.2+.25,.3), fres);
  float path = exp(-pow((p.x-uSun.x+g.x*30.)/(16.+dy*.55),2.));
  float gl = smoothstep(.62,.86, n1(w*vec2(5.,3.2)+vec2(uT*.7,uT*1.5)));
  c += cSun*gl*path*1.15*uPower*exp(-dy/(H*.7));
  c += mix(cHor,vec3(1.),.4)*exp(-dy/1.6)*.4;
  return mix(c, cDeep, smoothstep(H*.35,H*.97,dy));
}
vec3 under(vec2 p){                                          // looking through it
  float dy = -p.y, H = min(uWater,480.);
  vec3 c = mix(mix(cShal,cHor,.12), cDeep, 1.-exp(-dy/(H*.42)));
  float a = (p.x-uSun.x)/(dy+190.);
  float ray = n1(vec2(a*7.+uT*.05, uT*.16))*n1(vec2(a*19.-uT*.07, 3.+uT*.22));
  c += mix(cSun,cShal,.35)*ray*exp(-dy/(H*.5))*.95*uPower;
  float ca = abs(n1(vec2(p.x*.035+uT*.3, dy*.05-uT*.12))-.5);
  c += cSun*smoothstep(.07,0.,ca)*exp(-dy/24.)*.28*uPower;
  vec4 l = land(p);
  if(uKind==0) c = mix(c, mix(l.rgb*cShal*1.6, cDeep, clamp(dy/(H*.9),0.,.8)), l.a);
  c += mix(cHor,vec3(1.),.5)*exp(-dy/2.2)*.75;
  return mix(c, cDeep, smoothstep(H*.55,H*.98,dy));
}

vec3 trails(vec2 p, vec3 c){
  float fade = smoothstep(uPlot.w+4.,uPlot.w-26.,p.x)*smoothstep(uPlot.x-3.,uPlot.x+2.,p.x);
  if(uN>1){                                                  // the gap between the two
    float a = crest(0,p.x), b = crest(1,p.x), lo = min(a,b), hi = max(a,b);
    float in_ = smoothstep(lo,lo+2.,p.y)*smoothstep(hi,hi-2.,p.y);
    c = mix(c, a>b?uTint[0]:uTint[1], in_*fade*(.2+.12*n1(vec2(p.x*.03-uT*.6,p.y*.03))));
  }
  for(int i=uN-1;i>=0;i--){
    float y = crest(i,p.x), s = (crest(i,p.x+3.)-crest(i,p.x-3.))/6.;
    float sway = (n1(vec2(p.x*.012-uT*.5,float(i)*9.))-.5);
    float d = abs(p.y-y)/sqrt(1.+s*s);
    float wide = d/(1.+.9*sway);
    float pulse = .55+.75*pow(n1(vec2(p.x*.011-uT*.95,float(i)*5.+2.)),2.);
    vec3 t = uTint[i];
    c += t*(exp(-wide/7.)*.62+exp(-wide/26.)*.26)*pulse*fade;
    c = mix(c, mix(t,vec3(1.),.55), exp(-d*d/3.4)*fade);
  }
  return c;
}

void main(){
  vec2 p = gl_FragCoord.xy*uPx; p.y -= uWater;
  float wave = uSplit>.5 ? (n1(vec2(p.x*.012+uT*.35,uT*.2))-.5)*5. : 0.;
  vec3 c = p.y>=wave ? above(p) : (uSplit>.5 ? under(vec2(p.x,min(p.y,-.01))) : surface(p));
  if(uKind==3) c = trails(p,c);
  if(uRain>.5){
    vec2 q = vec2(p.x+p.y*.16, p.y);
    for(int i=0;i<2;i++){ float k=1.+float(i)*.8; vec2 g=vec2(q.x*.11*k, q.y*.0085*k+uT*(3.4-float(i)*.8));
      float n=hash(floor(g)+float(i)*31.); vec2 f=fract(g);
      c += vec3(.7,.78,.8)*step(.8,n)*smoothstep(.2,.0,abs(f.x-.5))*smoothstep(0.,.5,f.y)*smoothstep(1.,.6,f.y)*.13/k*smoothstep(-160.,20.,p.y); }
  }
  // the sky darkens a little behind the headline, at the top left
  float H = uRes.y-uWater, h = clamp(p.y/H,0.,1.);
  c *= 1.-.34*smoothstep(.45,.95,h)*smoothstep(uRes.x*.95,uRes.x*.1,p.x)*(1.-uMoon*.6);
  c = mix(c, .78+.17*(1.-exp(-(c-.78)/.17)), step(.78,c));
  c += (hash(gl_FragCoord.xy+fract(uT)*61.)-.5)/160.;         // dither: no banding
  frag = vec4(clamp(c,0.,1.),1.);
}`;

  const dotVert = `#version 300 es
in vec4 a; in vec4 b; uniform vec3 uView; out vec4 col;
void main(){ gl_Position = vec4(a.x/uView.x*2.-1., (a.y+uView.z)/uView.y*2.-1., 0., 1.); gl_PointSize = a.z*a.w; col = b; }`;
  const dotFrag = `#version 300 es
precision mediump float; in vec4 col; out vec4 frag;
void main(){ float d = length(gl_PointCoord-.5)*2.; float a = smoothstep(1.,.0,d); frag = vec4(col.rgb*(a*a+smoothstep(.45,.25,d)*.6)*col.a, 0.); }`;
  return { worlds, vert, frag, dotVert, dotFrag };
})();
