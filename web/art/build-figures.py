"""Build Blue Star's original riverfolk and objects. Run with Python 3; no dependencies."""
import json
import math
from pathlib import Path
import struct

TAU = 2 * math.pi
dest = Path(__file__).resolve().parents[1] / 'src/scene/assets/riverfolk.glb'
nodes, roots, meshes, views, accessors = [], [], [], [], []
binary = bytearray()


def node(name, parent=None, at=(0, 0, 0)):
    i = len(nodes)
    nodes.append(dict(name=name, translation=at))
    if parent is None:
        roots.append(i)
    else:
        nodes[parent].setdefault('children', []).append(i)
    return i


def tint(rgb, k=1):
    v = [int(rgb[i:i + 2], 16) / 255 for i in (0, 2, 4)]
    return tuple(max(0, min(255, round(255 * k * (((c + .055) / 1.055) ** 2.4 if c > .04045 else c / 12.92)))) for c in v) + (255,)


def attr(data, fmt, kind, ctype, bounds=False, normalized=False, target=34962):
    while len(binary) % 4:
        binary.append(0)
    offset = len(binary)
    pack = struct.Struct('<' + fmt).pack
    for values in data:
        binary.extend(pack(*values))
    views.append(dict(buffer=0, byteOffset=offset, byteLength=len(binary) - offset, target=target))
    a = dict(bufferView=len(views)-1, componentType=ctype, count=len(data), type=kind)
    if bounds:
        a.update(min=[min(col) for col in zip(*data)], max=[max(col) for col in zip(*data)])
    if normalized:
        a['normalized'] = True
    accessors.append(a)
    return len(accessors)-1


class Shape:
    """All visible parts on one articulation share one draw call and vertex palette."""
    def __init__(self):
        self.pos, self.norm, self.col = [], [], []

    def tri(self, a, b, c, rgb, shade=1):
        u = [b[i]-a[i] for i in range(3)]
        v = [c[i]-a[i] for i in range(3)]
        n = (u[1]*v[2]-u[2]*v[1], u[2]*v[0]-u[0]*v[2], u[0]*v[1]-u[1]*v[0])
        length = math.hypot(*n)
        if length < 1e-9:
            return
        self.pos.extend((a, b, c))
        self.norm.extend([tuple(x/length for x in n)]*3)
        self.col.extend([tint(rgb, shade)]*3)

    def rings(self, rings, rgb, variation=.02, offset=.5):
        # Rings: y, x radius, z radius, centre x, centre z; y may depend on azimuth.
        count = 10 if not hasattr(self, 'sides') else self.sides
        rows = []
        for ring in rings:
            y, rx, rz, *centres = ring
            dx, dz = (centres + [0, 0])[:2]
            row = []
            for j in range(count):
                theta = TAU*(j+offset)/count
                row.append((dx+rx*math.cos(theta), y(theta) if callable(y) else y, dz+rz*math.sin(theta)))
            rows.append(row)
        for j in range(count):
            k = (j+1) % count
            tone = 1 + variation * math.sin(37*j)
            for i in range(len(rows)-1):
                a,b,c,d=rows[i][j],rows[i+1][j],rows[i][k],rows[i+1][k]
                self.tri(a,b,c,rgb,tone)
                self.tri(c,b,d,rgb,tone)
            if 0 < j < count-1:
                self.tri(rows[0][0],rows[0][j],rows[0][j+1],rgb)
                self.tri(rows[-1][0],rows[-1][j+1],rows[-1][j],rgb)

    def oval(self, center, radii, rgb, sides=8):
        self.sides = sides
        cx,cy,cz=center
        rx,ry,rz=radii
        self.rings([(cy+ry*y,rx*w,rz*w,cx,cz) for y,w in [(-1,.3),(-.5,.88),(.18,1),(.74,.74),(1,.27)]],rgb)

    def stick(self, points, radii, rgb, n=5):
        # Cross-sections perpendicular to local tangent, so twigs and braid ties read side-on.
        rows = []
        for i, p in enumerate(points):
            prev, nex = points[max(0,i-1)], points[min(len(points)-1,i+1)]
            d = [nex[j]-prev[j] for j in range(3)]
            dl=math.hypot(*d); d=[v/dl for v in d]
            ref=(1,0,0) if abs(d[0])<.85 else (0,1,0)
            def cross(a,b):
                return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
            a=cross(d,ref); al=math.hypot(*a); a=[v/al for v in a]; b=cross(d,a)
            rows.append([tuple(p[j]+radii[i]*(math.cos(TAU*k/n)*a[j]+math.sin(TAU*k/n)*b[j]) for j in range(3)) for k in range(n)])
        for j in range(n):
            k=(j+1)%n
            for i in range(len(rows)-1):
                self.tri(rows[i][j],rows[i][k],rows[i+1][j],rgb)
                self.tri(rows[i][k],rows[i+1][k],rows[i+1][j],rgb)
            if 0<j<n-1:
                self.tri(rows[0][0],rows[0][j+1],rows[0][j],rgb)
                self.tri(rows[-1][0],rows[-1][j],rows[-1][j+1],rgb)

    def save(self, i):
        vertices, indices = {}, []
        for position, normal, color in zip(self.pos, self.norm, self.col):
            key = (position, tuple(round(v, 6) for v in normal), color)
            indices.append((vertices.setdefault(key, len(vertices)),))
        positions, normals, colors = zip(*vertices)
        attrs = dict(POSITION=attr(positions,'fff','VEC3',5126,True),
                     NORMAL=attr(normals,'fff','VEC3',5126),
                     COLOR_0=attr(colors,'BBBB','VEC4',5121,normalized=True))
        index = attr(indices,'H','SCALAR',5123,target=34963)
        nodes[i]['mesh']=len(meshes)
        meshes.append(dict(name=nodes[i]['name'],primitives=[dict(attributes=attrs,indices=index,material=0)]))


def person(name, reed):
    skin, blush, hair = ('bc8161','9e604b','342d28') if not reed else ('986849','814e39','303031')
    cloth = 'a5482a' if not reed else '31786e'
    light = 'e27b49' if not reed else '83b497'
    bright = 'f4bb69' if not reed else 'e6c18a'
    band = '3e6761' if not reed else 'b66534'
    leather, cord, pants = '72513c','573c30',('565d4b' if not reed else '555346')
    figure=node(name)
    # Unique node names persist through GLTFLoader's per-document name sanitization.
    def part(label,parent,at=(0,0,0)):
        return node(name+label,parent,at)
    hips=part('Pelvis',figure,(0,.77,0))
    coat=Shape()
    coat.rings([(-.17,.225,.155),(.04,.237,.16),(.19,.185,.13)],cloth)
    coat.rings([(-.159,.228,.16),(-.135,.23,.162)],light)
    coat.save(hips)
    torso=part('Torso',hips,(0,.1,0))
    g=Shape()
    g.rings([(-.10,.22,.15),(.06,.19,.13),(.32,.25,.157),(.415,.24,.137),(.458,.109,.095)],cloth)
    g.rings([(-.024,.221,.151),(.017,.209,.145)],cord)
    # A wrap with an asymmetric hem, border and warmth from hand-painted vertex colours.
    edge=lambda t:.235+(.08 if reed else .12)*math.cos(t)
    g.rings([(edge,.297,.183,0,-.009),(.356,.288,.172),(.445,.23,.141),(.472,.103,.092)], light)
    g.rings([(lambda t:edge(t)-.009,.298,.184,0,-.01),(lambda t:edge(t)+.014,.298,.184,0,-.01)],bright)
    # Woven arrow motifs follow the front edge of the wrap.
    for x in [.03,.075,.12,.165,.205]:
        y=.258+(.08 if reed else .12)*x/.297
        z=.185*math.sqrt(1-(x/.297)**2)-.006
        g.tri((x-.013,y+.012,z+.003),(x+.007,y-.006,z+.001),(x+.014,y+.018,z-.003),band)
    g.stick([(-.088,.445,.093),(-.056,.404,.147),(0,.387,.164),(.053,.413,.145),(.084,.45,.095)],
            [.006,.006,.008,.006,.006],cord)
    g.oval((0,.381,.166),(.018,.025,.009), '79a7a0' if not reed else 'e9b684',6)
    g.stick([(-.17,.397,.12),(-.064,.313,.169),(.14,.095,.139),(.194,-.011,.093)], [.018,.020,.020,.017],leather,5)
    g.oval((.162,-.015,.11),(.076,.090,.048),leather)
    g.oval((.16,.017,.149),(.015,.014,.008),bright)
    g.rings([(.40,.078,.072),(.55,.078,.078)],skin)
    g.save(torso)
    head=part('Head',torso,(0,.473,.005)); g=Shape();g.sides=12
    g.rings([(.010,.072,.087,0,.019),(.047,.122,.127,0,.014),(.138,.161,.148,0,.012),(.228,.172,.155),(.317,.152,.136),(.375,.095,.083)],skin)
    for side in (-1,1):
        g.oval((side*.159,.173,-.004),(.030,.048,.027),blush)
        g.oval((side*.068,.182,.147),(.027,.015,.014),'e7c9a8')
        g.oval((side*.064,.184,.157),(.012,.011,.007),hair)
        g.stick([(side*.035,.209,.158),(side*.072,.221,.14),(side*.117,.215,.099)],[.007,.012,.006],hair)
        g.oval((side*.104,.149,.128),(.025,.010,.006),blush)
    g.stick([(0,.197,.145),(0,.141,.178),(0,.132,.154)],[.015,.022,.014],skin)
    g.stick([(-.025,.095,.145),(0,.091,.153),(.031,.096,.141)],[.004,.006,.003],blush)
    hairline=lambda t:.116+.115*math.sin(t)+.017*math.cos(3*t)
    g.sides=12;g.rings([(hairline,.177,.169,0,-.012),(.269,.188,.177,0,-.013),(.359,.166,.144,-.011,-.015),(.389,.095,.075,-.024,-.021)],hair)
    if reed:
        # A pale reed-woven rain hat with a gently lifted brim and a dark woven band.
        g.sides=12
        g.rings([(lambda t:.273+.030*math.cos(t),.291,.268,0,-.022),(.314,.267,.241,0,-.022),(.424,.139,.127,0,-.031),(.466,.045,.042,0,-.031)],'c7a36e',.045)
        g.rings([(.353,.220,.200,0,-.027),(.371,.202,.184,0,-.027)],band)
        g.rings([(lambda t:.275+.030*math.cos(t),.292,.269,0,-.022),(lambda t:.283+.026*math.cos(t),.290,.266,0,-.022)],'9c784b')
    else:
        g.rings([(.266,.193,.183,0,-.013),(.295,.192,.179,0,-.013)],band)
        g.oval((-.06,.396,-.078),(.103,.092,.088),hair)
        g.stick([(-.119,.353,-.101),(-.07,.376,-.128),(-.005,.352,-.112)],[.011,.013,.009],bright)
    g.save(head)
    for side, sign in [('L',1),('R',-1)]:
        arm=part(side+'Arm',torso,(sign*.237,.34,.002));g=Shape()
        g.rings([(-.234,.048,.055,sign*.035,0),(-.09,.073,.07,sign*.019,0),(.037,.086,.081)],skin)
        g.rings([(-.11,.079,.079,sign*.019,0),(.018,.099,.087),(.061,.068,.063)],cloth)
        g.save(arm)
        fore=part(side+'Fore',arm,(sign*.035,-.219,0));g=Shape()
        g.rings([(-.207,.043,.045,sign*.004,.018),(-.084,.052,.052,0,.01),(.012,.051,.055)],skin)
        g.rings([(-.176,.049,.050,0,.014),(-.139,.054,.055,0,.012)],band)
        g.oval((sign*.005,-.228,.027),(.045,.061,.045),skin)
        g.oval((-sign*.028,-.215,.061),(.020,.030,.020),skin,6)
        g.save(fore)
        if side=='R':
            part('Hand',fore,(0,-.221,.051))
        thigh=part(side+'Leg',hips,(sign*.102,0,0));g=Shape()
        g.rings([(-.35,.064,.071,0,.009),(-.19,.086,.093),(.031,.11,.11)],pants)
        g.save(thigh)
        shin=part(side+'Shin',thigh,(0,-.339,.008));g=Shape()
        g.rings([(-.33,.048,.052,0,-.014),(-.188,.064,.068,0,-.008),(.016,.065,.071)],skin)
        g.rings([(-.314,.057,.058,0,-.013),(-.259,.062,.065,0,-.011)],leather)
        g.rings([(-.42,.071,.115,0,.054),(-.384,.075,.125,0,.049),(-.326,.059,.080,0,.009)],leather)
        g.save(shin)


def prop(name):
    g=Shape()
    if name in ('DryBranch','Willow'):
        live=name=='Willow'
        bark='817444' if live else '7f5639'
        g.stick([(-.29,.032,-.079),(-.09,.022,-.027),(.21,.033,.015),(.55,.039,.10),(.77,.033,.162)],[.032,.031,.027,.018,.005],bark,7)
        g.stick([(.14,.034,.009),(.28,.09,-.107),(.37,.113,-.196)],[.021,.014,.004],bark)
        g.stick([(.49,.035,.088),(.53,.12,.056),(.56,.144,.016)],[.014,.009,.004],bark)
        if live:
            for x,z in [(.34,-.17),(.53,.039),(.70,.145)]:
                g.oval((x,.105,z),(.085,.012,.029),'66914c')
    if name in ('Pebble','Stone'):
        g.oval((0,.055,0),(.115,.058,.085),'b1aa93' if name=='Pebble' else '617f73',7)
    if name=='Reed':
        g.stick([(-.29,.031,.01),(.12,.025,-.005),(.65,.045,.057)],[.014,.015,.008],'a59b60')
        g.stick([(.49,.038,.028),(.62,.055,.043),(.70,.058,.068)],[.017,.032,.01],'8c5e40')
        g.stick([(.07,.022,0),(.22,.04,-.08),(.37,.09,-.11)],[.008,.020,.003],'89974c')
    if name=='Shell':
        g.oval((0,.045,0),(.095,.049,.072),'c59c84',9)
        for i in range(4):
            x=(i-1.5)*.034
            g.stick([(0,.064,-.053),(x*.55,.093,-.009),(x,.067,.043)],[.002,.003,.001],'efcfb0',4)
    g.save(node(name))


person('Ochre',False)
person('Reedfolk',True)
for model in ('DryBranch','Willow','Pebble','Stone','Reed','Shell'):
    prop(model)
doc=dict(asset=dict(version='2.0',generator='Blue Star riverfolk workshop'),scene=0,scenes=[dict(nodes=roots)],nodes=nodes,meshes=meshes,
         materials=[dict(name='Mineral pigments',pbrMetallicRoughness=dict(metallicFactor=0,roughnessFactor=1))],
         accessors=accessors, bufferViews=views,buffers=[dict(byteLength=len(binary))])
manifest=json.dumps(doc,separators=(',',':')).encode()
manifest+=b' '*(-len(manifest)%4); binary.extend(b'\0'*(-len(binary)%4))
payload=struct.pack('<I4s',len(manifest),b'JSON')+manifest+struct.pack('<I4s',len(binary),b'BIN\0')+binary
dest.parent.mkdir(parents=True,exist_ok=True)
dest.write_bytes(struct.pack('<4sII',b'glTF',2,12+len(payload))+payload)
print(f'{dest.name}: {len(payload)+12:,} bytes')
