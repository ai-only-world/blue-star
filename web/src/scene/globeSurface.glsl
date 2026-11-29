// Land, ocean and the surveyed river share a continuous signed shoreline.
// Distances and frequencies are in planet space, so moving the camera does
// not slide patterns. Suppress frequencies smaller than a screen pixel.
uniform vec3 sun;
uniform vec3 observer;
uniform float drift;
varying vec3 radial;
varying vec3 groundNormal;
varying vec4 biome;
varying float cloudMass;

float resolvedNoise(vec3 p, float footprint, float frequency) {
  float visible = 1. - smoothstep(.32, .95, footprint * frequency);
  if (visible <= 0.) return .5;
  return .5 + (valueNoise(p*frequency)-.5)*visible;
}
void main() {
  vec3 n = normalize(radial);
  vec3 relief = normalize(groundNormal);
  float pixel = max(length(dFdx(n)),length(dFdy(n)));
  float brush = valueNoise(n*82. + vec3(6.,1.,18.));
  float fleck = resolvedNoise(n+vec3(.07,.45,.8),pixel,360.);
  float grit = resolvedNoise(n,pixel,1850.);
  float edge = biome.x + (brush-.5)*.0022 + (fleck-.5)*.00085;
  float aa = max(.00008, fwidth(edge)*.8);
  float land = smoothstep(-aa,aa,edge);

  float wet = clamp(biome.w + (brush-.5)*.19,0.,1.);
  float woods = clamp(biome.y + (brush-.47)*.33,0.,1.);
  float rock = clamp(biome.z + (brush-.5)*.28,0.,1.);
  vec3 meadow = mix(vec3(.545,.510,.312), vec3(.343,.485,.264), smoothstep(.20,.70,wet));
  meadow = mix(meadow, vec3(.162,.314,.204), woods*.83);
  float bedding = dot(n,vec3(-297.,449.,116.)) + 7.*brush + 2.*fleck;
  float stratum = sin(bedding) * (1.-smoothstep(.3,2.,fwidth(bedding)));
  vec3 stone = mix(vec3(.34,.354,.30),vec3(.65,.637,.54),clamp(brush*.48+fleck*.50+.12*stratum,0.,1.));
  vec3 soil = mix(meadow,stone,rock*.9);
  float beach = (1.-smoothstep(.0003,.004+brush*.003,edge))*(.79-.30*woods);
  soil = mix(soil,mix(vec3(.58,.535,.396),vec3(.77,.72,.55),fleck),beach);
  float polar = smoothstep(.83,.982,abs(n.y) + .022*(brush-.5));
  soil = mix(soil,vec3(.80,.85,.81),polar);
  soil *= .84 + .16*brush + .115*fleck + .065*grit;

  float depth = 1.-exp(-max(0.,-edge)*52.);
  vec3 water = mix(vec3(.176,.438,.413), vec3(.063,.258,.287), smoothstep(0.,.63,depth));
  water = mix(water,vec3(.052,.197,.241),depth);
  float phase = dot(n,vec3(287.,1813.,-562.)) + 7.*brush + 1.7*fleck + drift*3600.;
  float wave = sin(phase)*.5+.5;
  float fineWater = 1.-smoothstep(.65,2.6,fwidth(phase));
  float crest = wave*wave*wave*wave*fineWater*(.35+.65*brush);
  water += (.012*brush + .032*crest)*vec3(.65,.88,1.);
  float foam = 1.-smoothstep(0., max(aa,.0006), abs(edge+.0006));
  water = mix(water,vec3(.66,.79,.70),foam*(.26+.32*fleck));

  float solar = dot(n,sun);
  float day = smoothstep(-.27,.43,solar);
  // Skylight makes folds legible even when the midday sun is nearly overhead.
  vec3 sky = normalize(vec3(-.57,.77,.29));
  float facet = dot(relief,sky)-dot(n,sky);
  float slopeLight = clamp(.97 + .70*facet + .27*(dot(relief,sun)-solar),.49,1.31);
  vec3 pigment = mix(water,soil*slopeLight,land);
  vec3 lit = pigment * mix(vec3(.98,.99,1.),vec3(1.105,1.076,.984),max(0.,solar));
  vec3 night = pigment*vec3(.36,.47,.58)+vec3(.006,.016,.030);
  vec3 color = mix(night,lit,day);
  color *= 1.-cloudMass*(.08+.15*day);
  vec3 halfVector = normalize(observer+sun+vec3(.0001));
  float glint = max(0.,dot(n,halfVector));
  color += (1.-land)*day*(pow(glint,26.)*.068+pow(glint,150.)*(.095+.17*crest))*vec3(1.,.91,.70);
  float limb = pow(1.-max(0.,dot(n,observer)),3.);
  float dusk = 1.-smoothstep(.02,.38,abs(solar));
  color += vec3(.13,.058,.024)*dusk*(.15+limb);
  color = mix(color,mix(vec3(.10,.17,.25),vec3(.46,.65,.71),day),limb*.61);
  gl_FragColor = vec4(color,1.);
}
