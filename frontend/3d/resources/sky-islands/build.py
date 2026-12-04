"""Build the floating maritime relay and its survey quadcopter in Blender.

Run Blender in background mode with --python build.py. Add -- --preview to
render the home-page card into src/images/sky-islands.webp. Scene units are metres.
After export, run node resources/sky-islands/export-chunks.mjs from frontend/3d
to refresh the signed flight sectors and the overview used by the browser.
"""
import math
import random
import sys
from pathlib import Path

import bpy
from mathutils import Quaternion, Vector

SOURCE = Path(__file__).resolve().parent
MODELS = SOURCE.parents[1] / 'static/models/sky-islands'
MODELS.mkdir(exist_ok=True, parents=True)
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.unit_settings.system = 'METRIC'
rng = random.Random(97124)
TAU = math.tau
sin, cos, pi = math.sin, math.cos, math.pi


def collection(name):
    result = bpy.data.collections.new(name)
    scene.collection.children.link(result)
    return result


islands = collection('01 • Meridian / floating archipelago')
vehicle = collection('02 • Petrel / four-rotor survey aircraft')
studio = collection('03 • Publication camera and daylight')


def linear(rgb):
    values = [int(rgb[i:i + 2], 16) / 255 for i in (0, 2, 4)]
    return tuple(v / 12.92 if v < .04045 else ((v + .055) / 1.055) ** 2.4 for v in values) + (1,)


# A single vertex-colour material keeps the many pieces of an island inexpensive.
paint = bpy.data.materials.new('Hand-painted facets')
paint.use_nodes = True
bsdf = paint.node_tree.nodes.get('Principled BSDF')
bsdf.inputs['Roughness'].default_value = .77
colours = paint.node_tree.nodes.new('ShaderNodeVertexColor')
colours.layer_name = 'Palette'
paint.node_tree.links.new(colours.outputs['Color'], bsdf.inputs['Base Color'])


class Mesh:
    def __init__(self):
        self.vertices = []
        self.faces = []
        self.colours = []

    def add(self, points, faces, colour):
        offset = len(self.vertices)
        self.vertices.extend(points)
        for i, face in enumerate(faces):
            self.faces.append(tuple(offset + v for v in face))
            self.colours.append(colour if isinstance(colour, str) else colour[i])

    def finish(self, name, group, origin=(0, 0, 0)):
        mesh = bpy.data.meshes.new(name)
        mesh.from_pydata(self.vertices, [], self.faces)
        mesh.materials.append(paint)
        colours = mesh.color_attributes.new(name='Palette', type='BYTE_COLOR', domain='CORNER')
        palette = {key: linear(key) for key in set(self.colours)}
        for polygon, key in zip(mesh.polygons, self.colours):
            for loop in polygon.loop_indices:
                colours.data[loop].color = palette[key]
        mesh.update()
        obj = bpy.data.objects.new(name, mesh)
        group.objects.link(obj)
        obj.location = origin
        if group == islands:
            obj['solid'] = True
        return obj


def loft(m, rings, colour):
    """Connect CCW polygon rings ordered bottom to top."""
    sides = len(rings[0])
    faces = [tuple(reversed(range(sides)))]
    for level in range(len(rings) - 1):
        for i in range(sides):
            a = level * sides + i
            b = level * sides + (i + 1) % sides
            faces.append((a, b, b + sides, a + sides))
    faces.append(tuple(range((len(rings) - 1) * sides, len(rings) * sides)))
    m.add([v for ring in rings for v in ring], faces, colour)


def frustum(m, x, y, z, r0, r1, height, colour, sides=12, phase=0, aspect=1):
    rings = [[(x + radius * cos(i * TAU / sides + phase), y + radius * aspect * sin(i * TAU / sides + phase), z + dz)
              for i in range(sides)] for radius, dz in [(r0, 0), (r1, height)]]
    loft(m, rings, colour)


def box(m, xyz, sizes, colour, yaw=0):
    x, y, z = xyz
    dx, dy, dz = [v / 2 for v in sizes]
    ring = [(-dx, -dy), (dx, -dy), (dx, dy), (-dx, dy)]
    loft(m, [[(x + a*cos(yaw) - b*sin(yaw), y + a*sin(yaw) + b*cos(yaw), z+h) for a,b in ring] for h in [-dz,dz]], colour)


def bar(m, start, end, radius, colour, sides=8, tip=None):
    a, b = Vector(start), Vector(end)
    normal = (b-a).normalized()
    side = normal.cross(Vector((1,0,0)) if abs(normal.x) < .8 else Vector((0,1,0))).normalized()
    other = normal.cross(side)
    rings = [[p+r*(side*cos(i*TAU/sides) + other*sin(i*TAU/sides)) for i in range(sides)]
             for p,r in [(a,radius),(b,radius if tip is None else tip)]]
    loft(m, rings, colour)


grass = ['9bb965','aac874','90b465','a6c473','95b36a']
cliff = ['51566b','5d6173','64647a','626b7c','6e7181']
sandstone = ['b59784','ae8d7a','baa08c','a6887e']
chalk = 'f5ecce'
red = 'cf5744'
wood = '73615c'
metal = '354958'


def island(name, x, y, h, rx, ry, depth, turf=grass, stone=cliff):
    m = Mesh()
    count = 23
    angles = [TAU*(i+rng.uniform(-.16,.16))/count for i in range(count)]
    outline = [rng.uniform(.86,1.1) for _ in angles]
    rough = [rng.uniform(-.65,.65) for _ in angles]
    # Shared irregular outlines tie the turf lip, sediment bands and hanging keel together.
    layers = [(.065,-1.0,.06),(.38,-.76,.75),(.69,-.53,1.65),(.87,-.32,.65),
              (.92,-.26,.55),(.95,-.235,.5),(.99,-.112,.5),(1,-.067,.27),(.98,0,.15)]
    rings = []
    for scale, drop, noise in layers:
        ring = []
        for i, a in enumerate(angles):
            r = scale*outline[i]
            ring.append((x + rx*r*cos(a) + (1-scale)*rx*.18,
                         y + ry*r*sin(a) + (1-scale)*ry*.21, h + depth*drop + rough[i]*noise))
        rings.append(ring)
    colours = ['444957']
    for palette in [stone,stone,stone,sandstone,['e1c6a0','c6ac92'],sandstone,['607350','647c50'],turf]:
        colours.extend(rng.choice(palette) for _ in angles)
    colours.append(turf[1])
    # Partition turf into triangles for gentle colour changes, retaining a flat landmark deck.
    loft(m,rings,colours)
    m.faces.pop(); m.colours.pop()
    rim = rings[-1]
    for i in range(count):
        m.add([(x+.2*rx,y,h+.08),rim[i],rim[(i+1)%count]],[(0,1,2)],rng.choice(turf))
    for _ in range(int(rx*.8)):
        a = rng.uniform(0,TAU); r = rng.uniform(.52,.83)
        xx, yy = x+rx*r*cos(a), y+ry*r*sin(a)
        shard = rng.uniform(.45,1.1)*max(1,rx/8)
        frustum(m,xx,yy,h-depth*.75,shard*.09,shard,depth*rng.uniform(.38,.58),rng.choice(stone),5,a)
    m.finish(name,islands)


def pine(m,x,y,h,size):
    frustum(m,x,y,h-.12,size*.075,size*.05,size*.42,wood,7)
    for k,(start,r,height) in enumerate([(.20,.31,.56),(.42,.25,.46),(.61,.17,.42)]):
        tone = rng.choice([['396963','3f7166'],['4c8068','54846d'],['63916e','609774']][k])
        frustum(m,x,y,h+size*start,size*r,.009,size*height,tone,8,k*.21)


def broadleaf(m,x,y,h,size,foliage=('c1884e','dfa85d')):
    frustum(m,x,y,h-.08,size*.054,size*.026,size*.68,'7f6b57',7)
    for dx,dy,dz,r in [(-.19,0,.56,.29),(.18,.02,.66,.27),(0,.06,.79,.31)]:
        bar(m,(x,y,h+size*.39),(x+dx*size,y+dy*size,h+size*dz),size*.038,wood,6)
        xx,yy=x+dx*size,y+dy*size
        frustum(m,xx,yy,h+size*(dz-.13),r*size*.58,r*size,.17*size,foliage[0],7)
        frustum(m,xx,yy,h+size*(dz+.04),r*size,r*size*.48,.18*size,foliage[1],7)


def meadow(m,x,y,h,rx,ry):
    for _ in range(int(rx*3)):
        # A scattering of painted tussocks and cornflowers on the outer grass shelf.
        a=rng.uniform(0,TAU); r=rng.uniform(.53,.81)
        xx,yy=x+rx*r*cos(a),y+ry*r*sin(a)
        if rng.random()<.3:
            for dx,dy in [(-.10,0),(.09,-.06),(0,.14)]:
                frustum(m,xx+dx,yy+dy,h+.1,.065,.13,.20,'f5cb67',5)
        else:
            for j in range(3):
                angle=j*TAU/3+a
                tx,ty=cos(angle)*.10,sin(angle)*.10
                pts=[(xx-ty,yy+tx,h+.04),(xx+ty,yy-tx,h+.04),(xx+tx*1.7,yy+ty*1.7,h+.43)]
                m.add(pts,[(0,1,2),(2,1,0)],'789956')


def path(m,waypoints,h):
    for start,end in zip(waypoints,waypoints[1:]):
        a,b=Vector(start),Vector(end)
        d=b-a; angle=math.atan2(d.y,d.x)
        count=math.ceil(d.length/.72)
        for i in range(count):
            pt=a+d*(i+.5)/count
            box(m,(*pt,h+.115),(.51,.71,.085),rng.choice(['c5b191','d5c29c']),angle+rng.uniform(-.13,.13))


def beacon_tower(m,x,y,h):
    """Octagonal lantern room above a two-storey watch hall."""
    steps(m,x,y-4.1,h,2.45,2.35,.95,5)
    box(m,(x,y,h+.48),(4.8,3.7,.96),'b8bcad')
    chamber(m,x,y,h+.95,4.7,3.5,2.75)
    # An enclosed upper structure grows through the lower roof.
    box(m,(x,y,h+4.64),(2.89,2.57,2.86),plaster)
    hall(m,x,y,h+5.60,3.64,3.05,2.38)
    for i in range(8):
        a=TAU*i/8
        xx,yy=x+cos(a)*1.06,y+sin(a)*1.06
        bar(m,(xx,yy,h+6.0),(xx,yy,h+7.91),.09,timber,6)
    profile(m,x,y,h+6.08,[(0,.63),(.30,.96),(1.4,.96),(1.7,.56)],
            ['dcb16c','f7ce85','c38a52'],8)


def windmill(m,x,y,h):
    chamber(m,x,y+.50,h,4.8,3.6,3.56)
    # The cloth-sailed windwheel still identifies this ridge on a distant approach.
    hub=Vector((x,y-1.92,h+3.25))
    bar(m,(x,y-.25,h+3.25),hub,.22,timber,8)
    for i in range(4):
        a=.40+i*pi/2
        along=Vector((cos(a),0,sin(a)))
        across=Vector((-sin(a),0,cos(a)))
        bar(m,hub,hub+along*2.93,.075,timber,6)
        for k in range(3):
            inner=hub+along*(.73+k*.70)
            outer=inner+along*.62
            pts=[inner,outer,outer+across*.63,inner+across*.47]
            m.add(pts,[(0,1,2,3),(3,2,1,0)],'d7bb85')
    frustum(m,x,y+.4,h+5.61,.18,.05,.64,'a4a998',6)


def arch(m, start, end, low, rise, band, thickness):
    """Stone voussoirs outlining a genuine open elliptical arch."""
    a,b = Vector(start),Vector(end)
    along=(b-a).normalized(); cross=Vector((-along.y,along.x)); mid=(a+b)*.5
    span=(b-a).length*.5
    for i in range(15):
        angles=[i*pi/15,(i+1)*pi/15]
        verts=[]
        for s in [-1,1]:
            for radius,height,t in [(span,rise,angles[0]),(span+band,rise+band,angles[0]),
                                    (span+band,rise+band,angles[1]),(span,rise,angles[1])]:
                pt=mid+along*radius*cos(t)+cross*s*thickness*.5
                verts.append((pt.x,pt.y,low+height*sin(t)))
        m.add(verts,[(0,1,2,3),(7,6,5,4),(0,4,5,1),(1,5,6,2),(2,6,7,3),(3,7,4,0)],rng.choice(['e8d1a8','e0c49e','d8b594']))


def bridge(m):
    a,b = Vector((-3.4,13.6)),Vector((12.8,22.3))
    d=b-a; angle=math.atan2(d.y,d.x); normal=Vector((-d.y,d.x)).normalized()
    arch(m,a,b,-.78,4.45,.70,2.25)
    for i in range(24):
        t=(i+.5)/24; p=a+d*t; z=4.49+1.65*t
        box(m,(*p,z),(d.length/24+.025,2.55,.45),rng.choice(['c6aa87','d1b58e','d7bc92']),angle)
        for s in [-1,1]:
            q=p+normal*s*1.16
            if i%3==0:
                box(m,(*q,z+.57),(.18,.18,1.02),metal,angle)
            box(m,(*q,z+1.03),(d.length/24+.025,.12,.13),wood,angle)
        underside=-.78+4.45*math.sqrt(max(0,1-(2*t-1)**2))+.65
        if z-underside>.6 and i%2==0:
            box(m,(*p,(z+underside)/2),(.43,1.85,z-underside),sandstone[0],angle)


def observatory(m,x,y,h):
    # An open star observatory over an eight-sided terrace.
    frustum(m,x,y,h,3.78,3.65,1.24,'b5bfba',8,pi/8)
    frustum(m,x,y,h+1.24,3.86,3.86,.29,'d6d4be',8,pi/8)
    hall(m,x,y,h+1.50,5.38,4.42,3.33)
    hoop(m,(x,y,h+3.23),1.03,.12,'a98852',.35,-.48,16)
    hoop(m,(x,y,h+3.23),.99,.09,'76928a',-.62,.82,16)


# These landmarks are drawn in their own island-local coordinate system. The front
# of each forecourt faces Blender -Y (glTF +Z), with clearance for an approaching Petrel.
ivory, gold, jade, vermilion = 'f4ead4', 'deb06b', '358e86', 'a84a42'
ink, slate, lilac = '263d54', '465977', '8d79ae'


def profile(m, x, y, z, levels, colours, sides=12, aspect=1):
    """A turned silhouette with an independently painted band between each ring."""
    rings = [[(x+r*cos(i*TAU/sides), y+r*aspect*sin(i*TAU/sides), z+height)
              for i in range(sides)] for height, r in levels]
    face_colours = [colours[0]] + [c for c in colours for _ in range(sides)] + [colours[-1]]
    loft(m, rings, face_colours)


def hoop(m, center, radius, width, colour, tilt=0, angle=0, sides=32):
    """A faceted circular band with vertical, inclined or horizontal orientation."""
    a = Vector((cos(angle), sin(angle), 0))
    b = Vector((-sin(angle)*sin(tilt), cos(angle)*sin(tilt), cos(tilt)))
    n = a.cross(b)
    points, faces = [], []
    for i in range(sides):
        t = i*TAU/sides
        spoke = a*cos(t) + b*sin(t)
        for j in range(6):
            k = j*TAU/6
            points.append(Vector(center) + spoke*(radius+width*cos(k)) - n*(width*sin(k)))
        for j in range(6):
            u, v = i*6+j, i*6+(j+1)%6
            faces.append((u,v,(v+6)%(sides*6),(u+6)%(sides*6)))
    m.add(points,faces,colour)


def jewel(m,x,y,z,r,height,tones,lean=.12):
    facets = 6
    rings = [[(x+shift+r*scale*cos(i*TAU/facets),y+r*scale*sin(i*TAU/facets),z+height*level)
              for i in range(facets)] for level,scale,shift in [(0,.3,0),(.28,1,0),(.7,.8,lean), (1,.012,lean*1.5)]]
    loft(m,rings,[tones[0]] + [tones[(i+k)%len(tones)] for k in range(3) for i in range(facets)] + [tones[-1]])


# Design reference: Sword and Fairy 7, developer screenshots of Mingshu and Tianshi.
# https://store.steampowered.com/news/app/1543030/view/4018887653982994875
# Small courtyards use low enclosing halls; on the high islands a long stair,
# gate and raised main hall form a continuous axis visible from the flight path.
ink_tile, tile_glaze = '304c58', '44666d'
timber, cinnabar, plaster = '653e35', '9b443b', 'e9dec2'


def pavilion_roof(m,x,y,z,width,depth,height,tiles=(ink_tile,tile_glaze)):
    """Four swept tile planes meet at a short ridge. Model the eave soffit and hips."""
    # Section from eave to ridge. A shallow first pitch kicks upwards at the
    # outer corners, then a steeper inner plane rises to the ridge.
    stations = [(0,1,1,.44),(.10,.89,.79,.21),(.32,.77,.52,.08),(.62,.66,.26,.025),(1,.57,0,0)]
    def surface(t,u,v):
        level,wx,dy,lift=stations[t]
        return (x+wx*width*.5*u,y+dy*depth*.5*v,
                z+height*(level+lift*(abs(u)*abs(v))**3))
    # Each long slope has a small number of tile courses. Strips follow the
    # real curve into the corner so their rhythm reads from an oblique view.
    cuts=[-1,-.83,-.62,-.36,0,.36,.62,.83,1]
    for sy in [-1,1]:
        for i,(u,v) in enumerate(zip(cuts,cuts[1:])):
            for k in range(4):
                face=[surface(k,u,sy),surface(k,v,sy),
                      surface(k+1,v,sy),surface(k+1,u,sy)]
                if sy>0: face.reverse()
                m.add(face,[(0,1,2,3)],tiles[1] if (i in (1,5) and k>0) else tiles[0])
        if width>=4:
            rolls=int(width/.55)
            for i in range(1,rolls):
                u=2*i/rolls-1
                for k in range(3):
                    if height<1.6 and k==2:
                        continue
                    a=surface(k,u,sy); b=surface(k+1,u,sy)
                    w=.045
                    points=[(a[0]-w,a[1],a[2]+.02),(a[0],a[1],a[2]+.078),
                            (a[0]+w,a[1],a[2]+.02),(b[0]+w,b[1],b[2]+.02),
                            (b[0],b[1],b[2]+.078),(b[0]-w,b[1],b[2]+.02)]
                    faces=[(0,1,4,5),(1,2,3,4)]
                    if sy>0: faces=[tuple(reversed(f)) for f in faces]
                    m.add(points,faces,tiles[1])
        for sx in [-1,1]:
            hip=[surface(k,sx,sy) for k in range(5)]
            for a,b in zip(hip,hip[1:]):
                bar(m,a,b,width*.011,'688082',5)
            x0,y0,z0=hip[0]
            bar(m,hip[0],(x0+sx*width*.034,y0+sy*depth*.03,z0+height*.14),
                width*.015,'667c7a',5,width*.005)
    for sx in [-1,1]:
        for k in range(4):
            for v1,v2 in [(-1,0),(0,1)]:
                face=[surface(k,sx,v1),surface(k,sx,v2),
                      surface(k+1,sx,v2),surface(k+1,sx,v1)]
                if sx<0: face.reverse()
                if k==3: face=face[:3]
                m.add(face,[tuple(range(len(face)))],tiles[1])
    outline=[(u,-1) for u in cuts]+[(1,0)]+[(u,1) for u in reversed(cuts)]+[(-1,0)]
    outer=[surface(0,u,v) for u,v in outline]
    lower=[(xx,yy,zz-height*.10) for xx,yy,zz in outer]
    m.add(lower,[tuple(reversed(range(len(lower))))],timber)
    for i,a in enumerate(outer):
        j=(i+1)%len(outer)
        m.add([a,lower[i],lower[j],outer[j]],[(0,1,2,3)],'a38359')
    ridge=width*.285
    bar(m,(x-ridge,y,z+height),(x+ridge,y,z+height),width*.021,'7c8c84',6)
    for side in [-1,1]:
        foot=(x+ridge*side,y,z+height)
        turn=(x+ridge*side*1.10,y,z+height*1.09)
        bar(m,foot,turn,width*.022,'82918a',6,width*.028)
        bar(m,turn,(turn[0]-side*.04*width,y,z+height*1.26),width*.029,'89978a',6,width*.007)


def hall(m,x,y,z,width,depth,height,tiles=(ink_tile,tile_glaze),columns=cinnabar):
    """Raised pillar hall with a continuous front gallery beneath the eaves."""
    box(m,(x,y,z+.18),(width,depth,.36),'cfcdba')
    for u in [-.4,.4]:
        for v in [-.33,.33]:
            xx,yy=x+u*width,y+v*depth
            frustum(m,xx,yy,z+.36,width*.044,width*.031,height-.36,columns,8)
            box(m,(xx,yy,z+height-.3),(width*.113,depth*.17,.21),timber)
            box(m,(xx,yy,z+height-.16),(width*.165,depth*.22,.18),'b39668')
    box(m,(x,y,z+height-.10),(width*.94,depth*.89,.28),timber)
    pavilion_roof(m,x,y,z+height,width*1.32,depth*1.42,height*.69,tiles)


def chamber(m,x,y,z,width,depth,height,tones=(ink_tile,tile_glaze)):
    """Recessed plaster room, timber posts and lattice panels inside a roofed gallery."""
    hall(m,x,y,z,width,depth,height,tones)
    box(m,(x,y+depth*.12,z+height*.51),(width*.77,depth*.54,height*.92),plaster)
    face=y-depth*.16
    for side in [-1,1]:
        box(m,(x+side*width*.245,face,z+height*.54),(width*.17,.10,height*.48),'698484')
        for t in [-.30,.30]:
            box(m,(x+side*width*.245+width*.17*t,face-.06,z+height*.54),
                (.065,.05,height*.50),timber)
        box(m,(x+side*width*.245,face-.06,z+height*.56),(width*.18,.05,.07),timber)
    box(m,(x,face,z+height*.46),(width*.19,.13,height*.71),timber)
    box(m,(x,face-.10,z+height*.89),(width*.33,.12,height*.15),'365957')


def steps(m,x,front,z,width,run,rise,count):
    for i in range(count):
        h=rise*(i+1)/count
        box(m,(x,front+run*(i+.5)/count,z+h/2),(width,run/count+.01,h),
            'd7d2bd' if i%2 else 'ede4c9')


def mountain_gate(m):
    # A three-bay mountain gate. The threshold stays entirely open below the
    # suspended name board, including the old ring's approach and centreline.
    steps(m,0,-4.2,0,8.6,2.5,1.0,6)
    box(m,(0,.5,.5),(10.9,4.5,1),'c6c7ae')
    box(m,(0,.5,1.02),(11.2,4.65,.14),'e3ddc4')
    for side in [-1,1]:
        xx=side*3.05
        for yy in [-.72,1.6]:
            box(m,(xx,yy,1.30),(.83,.82,.46),'bfbbab')
            frustum(m,xx,yy,1.50,.34,.29,4.88,cinnabar,8,pi/8)
            for k in range(3):
                box(m,(xx,yy,5.64+k*.28),(.78+k*.31,.70+k*.28,.25),
                    (timber,'a4774e',timber)[k])
        # Low side passages frame the tall central bay and shelter a lantern.
        ex=side*5.16
        for yy in [-.60,1.5]:
            frustum(m,ex,yy,1.05,.21,.18,2.82,cinnabar,8)
        box(m,(side*4.28,.43,3.95),(2.77,2.30,.32),timber)
        pavilion_roof(m,side*4.71,.56,4.05,2.82,3.38,1.04)
        lantern(m,side*4.66,.30,2.1,.8)
    box(m,(0,.43,6.51),(7.2,3.00,.48),timber)
    box(m,(0,-1.11,6.30),(4.20,.23,.31),'a17a4e')
    box(m,(0,-1.26,6.0),(2.66,.18,.80),'b79d63')
    box(m,(0,-1.37,6.0),(2.47,.09,.62),'315552')
    # A single gilt mountain seal is legible on the approach. Its lower
    # shoulders repeat the split silhouette of the flanking passage roofs.
    peaks=[(-.96,-.14),(-.62,.10),(-.40,-.07),(0,.22),(.38,-.09),(.60,.08),(.94,-.14)]
    for (ax,az),(bx,bz) in zip(peaks,peaks[1:]):
        bar(m,(ax,-1.43,6+az),(bx,-1.43,6+bz),.046,'e5c687',6)
    pavilion_roof(m,0,.43,6.71,9.65,4.85,2.19)
    for side in [-1,1]:
        lantern(m,side*2.32,-.73,4.64,.86)


def archive(m):
    # A tall book pavilion flanked by two low stacks and an open reading terrace.
    steps(m,0,-2.95,0,5.6,2.25,.92,5)
    box(m,(0,1.3,.47),(7.83,4.30,.94),'bdc3b6')
    chamber(m,0,1.65,.94,6.87,4.55,2.87,('3b515e','536b72'))
    chamber(m,0,1.65,5.07,4.16,3.08,2.36,('425761','5a7377'))
    for side in [-1,1]:
        hall(m,side*3.88,.76,.12,2.08,2.54,2.15)


    # An illuminated book on the library steps identifies the reading island.
    for side in [-1,1]:
        corners=[(0,-4,.67),(side*1.25,-3.88,.87),(side*1.25,-3.12,1.29),(0,-3.25,1.14)]
        loft(m,[[(x,y,z-.11) for x,y,z in corners],corners],ivory)
        for k in range(3):
            yy=-3.84+k*.23
            bar(m,(side*.18,yy,.80+k*.14),(side*1.05,yy+.08,.96+k*.14),.023,'8f765e',5)
    box(m,(0,-3.56,.32),(2.75,1.24,.55),'a19c88')
    # Coloured book spines fill the wings of the lower gallery.
    for sign in [-1,1]:
        for tier in [0,1]:
            for k,tone in enumerate(['ab5751','567a77','bd9660','6d6580','5f858d']):
                box(m,(sign*(1.03+.24*k),-.84,1.38+tier*.78),(.21,.17,.63-.05*(k%3)),tone)
                box(m,(sign*(1.03+.24*k),-.94,1.21+tier*.78),(.18,.035,.06),gold)
            box(m,(sign*1.53,-.85,1.01+tier*.78),(1.47,.35,.13),wood)


def arcade(m):
    # A coin-operated cabinet built as a carnival proscenium with striped canopy.
    box(m,(0,1,2.7),(6,3.9,5.4),'3b4359')
    box(m,(0,-1.01,3.4),(4.95,.16,3.45),'cb855e')
    box(m,(0,-1.11,3.4),(4.48,.12,3.03),'294453')
    for x,z,col in [(-1.45,3.3,'e0c66d'),(-.65,3.75,'df876a'),(.15,4.20,'a7dace'),(.95,3.75,'df876a'),(1.6,3.3,'e0c66d')]:
        box(m,(x,-1.24,z),(.46,.08,.45),col)
    box(m,(0,-1.45,1.33),(6.7,1.7,.52),'bd645b')
    bar(m,(-1.65,-1.76,1.56),(-1.8,-1.76,2.29),.12,gold)
    profile(m,-1.8,-1.76,2.1,[(0,.21),(.21,.32),(.45,.15)],['e37e68','ef9a70'],8)
    for x,c in [(.54,'5cbcad'),(1.35,'efb65d'),(2.1,'da727d')]:
        frustum(m,x,-1.74,1.57,.28,.27,.16,c,10)
    for side in [-1,1]:
        for i in range(7):
            frustum(m,side*3.25,0,i*.8,.43,.39,.8,ivory if i%2 else 'bb5a5d',8)
    # The game entrance has matched crystal towers and a raised trial platform.
    for side in [-1,1]:
        x=side*4.52
        profile(m,x,-1.94,0,[(0,.92),(.35,.92),(.52,.68),(3.2,.50),(3.55,.79),(3.78,.79)],
                [ink,gold,'63758a',gold,ink],8)
        jewel(m,x,-1.94,3.77,.65,2.82,['6c98bd','9fe2db','578cae'],side*.15)
        jewel(m,x+side*.62,-1.61,3.42,.31,1.28,['a47fab','d5abd2'],side*.17)
    for z,r,c in [(0,2.43,'7d7890'),(.2,2.16,gold),(.32,1.99,'53677d')]:
        frustum(m,0,-3.25,z,r,r,.15,c,8,pi/8)
    hoop(m,(0,-3.25,.49),1.43,.055,'96e1cf',pi/2,sides=8)
    for i in range(12):
        a=i*TAU/12;b=(i+1)*TAU/12
        m.add([(4.5*cos(a),1+3.1*sin(a),5.45),(4.5*cos(b),1+3.1*sin(b),5.45),(0,1,8.55)],
              [(0,1,2)],ivory if i%2 else 'be625f')
    bar(m,(0,1,8.35),(0,1,10),.09,gold)
    m.add([(0,1,9.95),(0,1,9.15),(1.65,1,9.6)],[(0,1,2),(2,1,0)],'57a6a0')


def lantern(m,x,y,z,scale):
    levels=[(0,.05),(.45,.06),(.52,.4),(.8,.57),(1.2,.57),(1.48,.4),(1.54,.28)]
    profile(m,x,y,z,[(h*scale,r*scale) for h,r in levels],
            [gold,'a95341','e58456','f7bd76','ea9960',gold],10)


def tea_house(m):
    hall(m,0,1.3,0,6.7,5.6,3.25,('784859','a15557'))
    hall(m,0,1.3,4.62,3.8,3.2,2.15,('5b5468','6d6a80'))
    for x in [-3.25,-1.65,1.65,3.25]:
        lantern(m,x,-1.65,1.12,1)
    for x in [-4.6,4.6]:
        bar(m,(x,-1.6,0),(x,-1.6,5.45),.12,wood)
        bar(m,(x,-1.6,5.4),(x,-.42,5.4),.10,wood)
        lantern(m,x,-.44,3.54,1.2)
    for x in [-1.72,1.72]:
        frustum(m,x,-1.4,.39,.72,.72,.14,'9b735e',10)
        frustum(m,x,-1.4,.54,.16,.16,.49,wood,8)
        frustum(m,x,-1.4,1.03,.8,.8,.13,'ad7157',10)


def wish_shelves(m):
    # Three open bays hold ranked folios under a freestanding moon arch.
    for j,(x,z) in enumerate([(-3.15,3.95),(0,5.25),(3.15,3.95)]):
        box(m,(x,2.05,.24),(3.32,2.35,.48),ivory)
        for side in [-1,1]:
            box(m,(x+side*1.42,2.05,z/2),(.21,1.57,z),wood)
        for tier in range(3):
            level=.48+tier*(z-.78)/3
            box(m,(x,1.89,level),(2.95,1.64,.15),'ac865e')
            for i in range(6):
                tone=['508c88','b56462','877090','d8ae70','69849b','a57868'][(i+j+tier)%6]
                height=(z-.85)/3*(.68+.08*((i+j)%4))
                xx=x-1.14+i*.45
                box(m,(xx,1.74,level+.09+height/2),(.37,.87,height),tone)
                for dz in [.17,height-.10]:
                    box(m,(xx,1.285,level+dz),(.33,.04,.065),gold)
        pavilion_roof(m,x,2.05,z,3.55,2.86,1.21,('477f80','518e89'))
    for side in [-1,1]:
        profile(m,side*2.42,-2.12,0,[(0,.51),(.32,.48),(2.07,.26),(2.38,.41)],
                [ivory,'708b90',gold],8)
    arch(m,(-2.42,-2.12),(2.42,-2.12),2.38,2.25,.28,.47)
    for x in [-2.42,2.42]:
        lantern(m,x,-2.12,1.24,.67)


def mountain(m):
    # A switchback dirt track climbs three terraced ledges to the summit flags.
    for x,y,r,top in [(-2.2,1.5,4.7,7.2),(2.9,2.9,3.55,9.85),(-4.75,2.8,2.55,5.2)]:
        profile(m,x,y,0,[(0,r),(top*.42,r*.73),(top*.56,r*.52),(top*.81,r*.38),(top,.07)],
                ['687b75','a19e87','798983','d8dbbf'],7)
    route=[(-2.9,-5,.18),(-4.8,-2.95,.85),(1.6,-2.34,2.05),(-2.65,-1.35,3.78),
           (2.48,-.30,5.05),(.0,.78,6.5),(2.9,2.82,9.65)]
    for a,b in zip(route,route[1:]):
        dx,dy=b[0]-a[0],b[1]-a[1]
        length=math.hypot(dx,dy)
        ox,oy=-dy/length*.67,dx/length*.67
        corners=[(a[0]+ox,a[1]+oy,a[2]),(a[0]-ox,a[1]-oy,a[2]),
                 (b[0]-ox,b[1]-oy,b[2]),(b[0]+ox,b[1]+oy,b[2])]
        loft(m,[[(x,y,z-.35) for x,y,z in corners],corners],'c19872')
        for k in range(4):
            u=(k+.4)/4
            xx,yy,zz=[a[i]+(b[i]-a[i])*u for i in range(3)]
            box(m,(xx,yy,zz+.075),(.12,.53,.09),'f4d7a5',math.atan2(dy,dx))
    for x in [2.0,3.75]:
        bar(m,(x,2.8,8.7),(x,2.8,12),.087,wood,7)
    for k in range(4):
        for j in [0,1]:
            box(m,(2.23+k*.435,2.8,11.39+j*.26),(.44,.07,.27),ivory if (k+j)%2 else ink)


def orrery(m):
    for z,r,c in [(0,5.1,'d5c6aa'),(.26,4.55,ivory),(.48,3.4,'657f89'),(.59,2.9,'495c73')]:
        frustum(m,0,.8,z,r,r,.18,c,16,pi/16)
    for i in range(8):
        a=i*TAU/8
        tri=[(.3,0),(.82,-.32),(2.75 if i%2==0 else 1.92,0),(.82,.32)]
        m.add([(r*cos(a)-v*sin(a),.8+r*sin(a)+v*cos(a),.78) for r,v in tri],[(0,1,2,3)],gold)
    profile(m,0,.8,.8,[(0,1.1),(.48,.72),(1.6,.40),(2.4,1.05)], [ivory,'64868a',gold],8)
    for tilt,angle,r,c in [(0,0,3.0,gold),(.65,.78,2.85,'61afa8'),(-.6,-.64,2.57,gold),(pi/2,0,2.99,'628b96')]:
        hoop(m,(0,.8,5.94),r,.12,c,tilt,angle)
    jewel(m,0,.8,4.72,.72,2.35,['ecba78','e6aa59','fae1aa'],0)
    for x in [-4.2,4.2]:
        for y in [-1.1,2.7]:
            profile(m,x,y,0,[(0,.56),(.33,.44),(2.4,.28),(2.6,.55)], [ivory,'8aafa2',gold],8)
            jewel(m,x,y,2.6,.31,1.1,['68bab3','b8ecce'],0)


def bowling(m):
    for k in range(9):
        box(m,((k-4)*.67,-.27,.20),(.66,10.4,.26),'c7925d' if k%2 else 'dbb574')
    for x in [-3.26,3.26]:
        box(m,(x,-.27,.31),(.31,10.8,.38),'6a7c83')
    for row in range(4):
        for col in range(row+1):
            x=(col-row/2)*1.31
            profile(m,x,-.25+row*1.15,.34,[(0,.31),(.15,.44),(.66,.50),(1.12,.35),
                    (1.36,.21),(1.53,.19),(1.65,.20),(1.79,.23),(2.02,.33),(2.26,.27),(2.39,.09)],
                    [ivory,ivory,ivory,ivory,'d34f52',ivory,'d34f52',ivory,ivory,ivory],10)
    ball=(2.05,-3.55,1.4)
    profile(m,*ball[:2],.36,[(0,.24),(.26,.68),(.7,.94),(1.23,.94),(1.72,.64),(1.9,.16)],
            ['634a66','805777','9a6588','9a6588','ad769a'],12)
    for dx,dy in [(-.18,-.22),(.19,-.22),(.02,.07)]:
        frustum(m,ball[0]+dx,ball[1]+dy,2.17,.095,.095,.035,ink,8)
    for x in [-3.85,3.85]:
        bar(m,(x,3.65,0),(x,3.65,4.43),.17,ink)
        jewel(m,x,3.65,4.43,.35,.8,[gold,ivory],0)
    arch(m,(-3.85,3.65),(3.85,3.65),4.23,2.30,.39,.60)


def white_jade(m):
    """Mountain temple compound with a stair axis, flanking belfries and rear sanctuary."""
    tiles=('345863','4d7479')
    # Courtyard rises from the arrival landing to an upper terrace.
    steps(m,0,-7.65,0,4.65,5.0,2.55,11)
    box(m,(0,1.37,1.27),(12.7,8.35,2.54),'b5bfba')
    box(m,(0,1.37,2.59),(13.0,8.52,.24),'e3e0cc')
    for side in [-1,1]:
        for i in range(6):
            yy=-7.48+i*.90
            zz=(i+.5)*.445
            box(m,(side*2.48,yy,zz+.40),(.35,.38,.89),'d2d4c3')
            frustum(m,side*2.48,yy,zz+.85,.26,.08,.21,'eff0dc',4,pi/4)
        bar(m,(side*2.48,-7.5,.74),(side*2.48,-2.68,3.26),.12,'e0dfce',6)
        # The wings extend sideways toward the two independent drum towers.
        hall(m,side*5.12,2.65,2.73,2.24,3.10,2.01,tiles,'93544a')
        xx=side*7.66
        box(m,(xx,-.10,.76),(3.21,3.34,1.52),'aebbb4')
        chamber(m,xx,-.10,1.52,3.25,3.14,2.46,tiles)
        hall(m,xx,-.10,4.88,2.22,2.12,1.83,tiles,'94564d')
        lantern(m,xx,-.36,5.20,.71)
    # A double-eaved principal hall with a continuous clerestory. Its broad
    # ridge spans the stair axis; the bell towers remain lower on either side.
    chamber(m,0,2.0,2.73,8.56,5.25,3.66,tiles)
    box(m,(0,2.0,7.18),(6.30,3.53,3.21),plaster)
    for side in [-1,1]:
        for xx in [-2.57,-1.30,0,1.30,2.57]:
            box(m,(xx,2.0+side*1.79,8.40),(.15,.13,1.85),cinnabar)
    hall(m,0,2.0,8.04,6.65,3.95,1.63,tiles,cinnabar)
    for xx in [-2.75,2.75]:
        lantern(m,xx,-.02,4.53,.8)
    # Two roof levels of the rear scripture tower emerge above the main ridge.
    box(m,(0,6.48,2.0),(5.15,3.20,4.0),'bfc8bb')
    chamber(m,0,6.48,3.95,4.37,3.17,3.19,tiles)
    chamber(m,0,6.48,8.30,3.29,2.65,2.60,tiles)
    hall(m,0,6.48,11.91,2.24,2.0,1.80,tiles)


def workshop(m):
    # A brass-trussed drafting crane poised above two enamelled project boards.
    for x in [-3.62,3.62]:
        frustum(m,x,1.3,0,.94,.67,.76,'ab8f79',8)
        box(m,(x,1.3,3.82),(.36,.42,6.6),ink)
        for j in range(4):
            z=1+j*1.36
            bar(m,(x-.54,1.3,z),(x+.54,1.3,z+1.32),.105,gold)
            bar(m,(x+.54,1.3,z),(x-.54,1.3,z+1.32),.105,gold)
    for z in [6.4,7.55]:
        bar(m,(-4.6,1.3,z),(5.55,1.3,z),.16,ink)
    for j in range(9):
        a=-4.6+j*1.12
        bar(m,(a,1.3,6.4),(a+.56,1.3,7.55),.095,gold)
        bar(m,(a+.56,1.3,7.55),(a+1.12,1.3,6.4),.095,gold)
    for x,z in [(-1.78,3.8),(1.62,2.98)]:
        bar(m,(x,1.3,6.82),(x,1.3,z+1.32),.07,wood)
        box(m,(x,1.3,z),(3.15,.32,2.50),gold)
        box(m,(x,1.09,z),(2.86,.16,2.19),'396b79')
        for j in range(3):
            box(m,(x, .99,z-.64+j*.63),(2.49,.035,.027),'81aaa7')
        for j in range(6):
            box(m,(x-1.13+j*.45,.99,z),(.023,.035,1.91),'81aaa7')
        for j,(xx,zz) in enumerate([(-.9,-.26),(-.40,.45),(.34,-.10),(1,.60)]):
            jewel(m,x+xx,.85,z+zz,.1,.23,[ivory,gold],0)
            if j:
                bar(m,(x+old_x,.89,z+old_z),(x+xx,.89,z+zz),.046,ivory)
            old_x,old_z=xx,zz
    bar(m,(5.1,1.3,6.55),(5.1,1.3,3.7),.07,wood)
    jewel(m,5.1,1.3,2.4,.65,1.4,['59a59d','8dc4b6','d4e6ca'],0)
    hoop(m,(-3.64,.96,6.99),1.32,.19,gold)
    for j in range(8):
        a=j*TAU/8
        bar(m,(-3.64,.96,6.99),(-3.64+1.30*cos(a),.96,6.99+1.30*sin(a)),.082,ink)


def wig_salon(m):
    profile(m,0,1.15,0,[(0,2.2),(.33,2.2),(.53,1.75),(.67,1.75),(1.95,.58),(2.6,.58)],
            [ivory,gold,ivory,'6a8b89',gold],12)
    profile(m,0,1.15,2.58,[(0,.48),(.37,.82),(1.25,1.2),(2.12,1.30),(2.7,.94)],
            ['e6c295','e6c295','f3d7ab','f1d2a5'],14,.88)
    for x in [-.4,.4]:
        box(m,(x,.116,4.13),(.31,.09,.069),ink)
    # A parted fringe sweeps to the temples, ringlets frame the face and back.
    profile(m,0,1.2,4.57,[(0,1.38),(.65,1.35),(1.05,.97),(1.21,.37)],
            ['8a527b','ae6487','c67c98'],14)
    for i in range(14):
        a=TAU*i/14
        x,y=1.23*cos(a),1.15+1.14*sin(a)
        if sin(a)<-.62:
            continue
        tone=['ae6487','975882','c7839b'][i%3]
        old=(x,y,5.05)
        for j in range(1,6):
            t=j/5
            p=(x+.27*sin(t*TAU+i),y+.21*cos(t*TAU+i),5.05-t*(2.48+.4*cos(a)))
            bar(m,old,p,.34-.12*t,tone,7,.34-.17*t)
            old=p
    for side in [-1,1]:
        bar(m,(side*.05,.18,5.35),(side*.58,-.02,4.89),.32,'d0889e',7,.29)
        bar(m,(side*.58,-.02,4.89),(side*1.12,.23,4.35),.30,'c47691',7,.11)
    # An oversized gilt hand mirror identifies this island from its rear approach.
    bar(m,(3.2,2.55,0),(3.2,2.55,4.15),.22,gold)
    hoop(m,(3.2,2.55,5.3),1.63,.20,gold)
    pts=[(3.2+1.53*cos(i*TAU/16),2.55,5.3+1.53*sin(i*TAU/16)) for i in range(16)]
    m.add(pts,[tuple(range(16)),tuple(reversed(range(16)))],'9bc7c5')


def konami_garden(m):
    # A giant gamepad rests upright like a gate. The lemon sits in its crown.
    outline=[(-3.85,-.62),(-3.65,1.10),(-2.87,1.79),(2.87,1.79),(3.65,1.10),
             (3.85,-.62),(3.37,-1.65),(2.73,-1.72),(1.6,-.78),(-1.60,-.78),(-2.73,-1.72),(-3.37,-1.65)]
    for depth,offset,scale,c in [(1.04,1.2,1,ink),(.26,.6,.95,'a5b9af')]:
        points=[(x*scale,offset+dy,3.1+z*scale) for dy in [-depth/2,depth/2] for x,z in outline]
        n=len(outline)
        m.add(points,[tuple(reversed(range(n))),tuple(range(n,2*n))]+
              [(j,(j+1)%n,(j+1)%n+n,j+n) for j in range(n)],c)
    box(m,(-2.14,.39,3.52),(1.35,.17,.41),ink)
    box(m,(-2.14,.39,3.52),(.43,.17,1.37),ink)
    for x,z,c in [(1.56,3.5,'c46d70'),(2.18,3.98,'e0b468'),(2.69,3.5,jade),(2.18,3.05,lilac)]:
        bar(m,(x,.5,z),(x,.25,z),.24,c,10)
    for x in [-.33,.33]:
        box(m,(x,.39,2.99),(.41,.16,.16),ink)
    for x in [-2.8,2.8]:
        frustum(m,x,1.45,0,.63,.43,1.84,'9e957a',8)
    lemon = [(0,.10),(.23,.52),(.52,1.12),(1.02,1.57),(1.64,1.68),(2.29,1.36),(2.77,.68),(3,.27),(3.18,.1)]
    profile(m,0,1.15,4.93,lemon,['e0a83c','dfb741','eac751','f1d15a','f9db63','f0ce59','e8bd47','dbad40'],12,.8)
    bar(m,(0,1.15,7.98),(.40,1.15,8.71),.085,wood)
    m.add([(.26,1.1,8.42),(1.23,.98,8.24),(2.0,1.12,8.68),(.97,1.32,8.77)],
          [(0,1,2,3),(3,2,1,0)],'6da273')
    for i in range(4):
        x=(i-1.5)*1.14
        box(m,(x,-2.92,.20),(.96,.96,.36),'737d8d')
        angle=[pi/2,pi/2,-pi/2,-pi/2][i]
        end=Vector((x+.28*cos(angle),-2.92+.28*sin(angle),.39))
        start=Vector((x-.27*cos(angle),-2.92-.27*sin(angle),.39))
        bar(m,start,end,.046,ivory,5)
        for delta in [-.73,.73]:
            bar(m,end,end-Vector((.22*cos(angle+delta),.22*sin(angle+delta),0)),.046,ivory,5)


# Blender +Y maps to glTF -Z. Keep the nearest cove open towards the beacon.
layout = [
    ('Launch_Cay',0,-28,.5,8,8,9), ('Beacon_Head',-10,10,4,12,9,16),
    ('Mill_Hill',18,24,6,10,8,20), ('Atlas_Observatory',-32,46,14,12,10,21),
    ('Copper_Arch',36,54,11,12,8,14), ('Cedar_Shelf',-42,1,0,10,8,15),
    ('Pendant_Reef',26,-10,-3.5,5.8,6.2,11), ('North_Pines',1,75,19,11,10,24),
    ('Sundial_Spire',-58,76,10,8,8,18), ('Twin_Summit',56,87,22,13,10,25),
    ('Far_Ridge',-26,103,15,12,8,24), ('Leeward_Skerry',-23,-23,-4,4.5,5,12),
    ('Fern_Skerry',4,41,-7,4.5,4.4,9), ('Low_Skerry',55,20,-5,6.3,5,14),
]
for name,x,y,h,rx,ry,depth in layout:
    island(name,x,y,h,rx,ry,depth)
    detail = Mesh()
    if name == 'Launch_Cay':
        frustum(detail,x,y,h+.09,3.2,3.2,.22,'63787b',20)
        # A broken landing circle and the H are legible during descent.
        for i in range(20):
            a=i*TAU/20
            box(detail,(x+2.61*cos(a),y+2.61*sin(a),h+.328),(.15,.53,.012),'f2ddac',a)
        for dx in [-.59,.59]:
            box(detail,(x+dx,y,h+.33),(.23,2.12,.018),'f9ecc6')
        box(detail,(x,y,h+.33),(1.1,.23,.018),'f9ecc6')
        hall(detail,x-4.16,y-.4,h+.09,2.64,2.50,2.10)
    elif name == 'Beacon_Head':
        beacon_tower(detail,x-2.2,y+1.7,h+.09)
        chamber(detail,x+3.5,y-.85,h+.09,3.65,2.62,1.93)
        path(detail,[(x-1,y-1),(x+1,y-3.5),(x+4.8,y-3.5),(x+7,y+3.3)],h)
    elif name == 'Mill_Hill':
        windmill(detail,x+.5,y+.4,h+.09)
    elif name == 'Atlas_Observatory':
        observatory(detail,x,y,h+.09)
    elif name == 'Copper_Arch':
        arch(detail,(x-5.6,y),(x+5.6,y),h,7.1,1.37,2.35)
    elif name == 'North_Pines':
        chamber(detail,x,y+1.3,h+.09,6.25,4.23,3.12)
    elif name in ['Twin_Summit','Far_Ridge']:
        for dx,dy,r,hh in [(-2.8,1.2,4.5,9.5),(2.1,-.3,3.8,7.2),(4,1.5,2.4,5.5)]:
            frustum(detail,x+dx,y+dy,h,r,r*.39,hh*.63,'697a86',7,.32)
            frustum(detail,x+dx,y+dy,h+hh*.63,r*.39,.05,hh*.37,'e1e9dc',7,.32)
    elif name == 'Sundial_Spire':
        frustum(detail,x,y,h,1.45,.68,7.5,'bcc6ab',6)
        frustum(detail,x,y,h+7.5,.68,.02,1.85,'f4cd89',6)
    for i in range(max(3,int(rx*1.3))):
        a=rng.uniform(0,TAU); r=rng.uniform(.53,.80)
        xx,yy=x+cos(a)*rx*r,y+sin(a)*ry*r
        planting=Mesh() if name == 'Launch_Cay' and xx<x-2 else detail
        if name in ['Mill_Hill','Beacon_Head'] and xx>x and yy<y:
            continue
        if i%3==0:
            boulder=rng.uniform(.35,.85)
            frustum(planting,xx,yy,h-.02,boulder,boulder*.63,boulder*.65,'839488',6,a,.7)
        else:
            tree=broadleaf if name in ['Beacon_Head','Copper_Arch','Leeward_Skerry'] and i%4<2 else pine
            tree(planting,xx,yy,h+.04,rng.uniform(1.5,3.6))
    meadow(detail,x,y,h,rx,ry)
    detail.finish(name+'_Landmarks',islands)
viaduct=Mesh()
bridge(viaduct)
viaduct.finish('Meridian_Viaduct',islands)
spawn = bpy.data.objects.new('Spawn_Player',None)
islands.objects.link(spawn)
spawn.location = (0,-20,5)
spawn.empty_display_type = 'ARROWS'
spawn['forward'] = 'glTF -Z'


# All distances are in metres. The near gate frames the departure heading. The
# higher palace and armillary rise above the pre-existing maritime relay.
realms = [
    ('intro',         3,  -1,  2.4,  8, 7.2, 12, mountain_gate),
    ('requirements',-26,  -6,  5.2,  9, 8.1, 15, wish_shelves),
    ('arcade',      -51, -27,  1.5,  8, 7.5, 12, arcade),
    ('chat',         48,  -1,  8.0,  9, 8.0, 16, tea_house),
    ('blog',         29, -36,  3.4,  8, 7.6, 14, archive),
    ('mountain',    -67,  31, 11.2, 10, 8.0, 19, mountain),
    ('crossroads',    7,  53, 13.0,  9, 8.2, 17, orrery),
    ('playground',   73,  32,  5.2,  8, 8.9, 14, bowling),
    ('information',   0, 107, 26.0, 12,10.5, 23, white_jade),
    ('projects',     75,  69, 17.0,  9, 7.8, 17, workshop),
    ('wigs',        -56, 109, 18.5,  7, 6.8, 14, wig_salon),
    ('konami',       35, 120, 20.0,  8, 7.6, 16, konami_garden),
]
for key,x,y,h,rx,ry,depth,draw in realms:
    turf = ['90b39b','a9c1a0','9bbba2'] if key in ['intro','information','chat','crossroads'] else grass
    stone = ['586575','617783','667a82','6c7185'] if key in ['intro','information','wigs'] else cliff
    island('Realm_'+key,x,y,h,rx,ry,depth,turf,stone)
    detail=Mesh()
    draw(detail)
    # Inlaid arrival dais close to the turf edge. Above it the flight volume stays empty.
    approach=-ry*.84
    frustum(detail,0,approach,.03,1.48,1.48,.19,'607b80',12,pi/12)
    hoop(detail,(0,approach,.24),1.19,.056,gold,pi/2,sides=12)
    for side in [-1,1]:
        px,py=side*rx*.71,ry*.36
        if key == 'intro':
            broadleaf(detail,px,py,.07,3.55,('b77280','d9979c'))
            # Keep the downstream seeded landscape in sync with its original planting.
            pine(Mesh(),0,0,0,2.87)
        elif key in ['information','wigs','chat']:
            broadleaf(detail,px,py,.07,4.95 if key=='information' else 3.35,('ca8998','eca5ae'))
            if key=='information':
                broadleaf(detail,side*8.65,-.50,.07,3.45,('c88093','f2b2b5'))
        else:
            pine(detail,px,py,.07,2.87)
        for i in range(2):
            jewel(detail,side*(rx*.77+i*.39),-ry*.27+i*.52,-.25,.28+.13*i,1.45+.63*i,
                  ['69aaa6','98c8bb','c2e0c8'],side*.10)
    if key in ['information','chat','intro']:
        # Two narrow cataracts spill over the terrace, breaking the long cliff silhouette.
        for side in [-1,1]:
            offset=side*rx*.55
            front=-ry*.82
            for k,c in enumerate(['86c4ca','acd9d8','75b9c4','d6efdf']):
                a=offset+.26*k
                strip=[(a,front+.55,.12),(a,front-.33,-.42),(a-.10,front-.62,-depth*.40),
                       (a+side*.20,front-.88,-depth*(.68+.08*(k%3)))]
                for j in range(3):
                    v0,v1=strip[j:j+2]
                    width=.28-j*.045
                    detail.add([v0,(v0[0]+width,*v0[1:]),(v1[0]+width*.85,*v1[1:]),v1],
                               [(0,1,2,3),(3,2,1,0)],c)
    detail.finish('Landmark_'+key,islands,(x,y,h+.08))
    anchor=bpy.data.objects.new('Portal_'+key,None)
    islands.objects.link(anchor)
    anchor.location=(x,y+approach,h+3.4)
    anchor.empty_display_type='CIRCLE'
    anchor.empty_display_size=1.25

# Petrel: ceramic shell, charcoal belly, navigation lamps and an underslung optic.
airframe = Mesh()
body_outline = [(-.26,-.51),(.26,-.51),(.37,-.25),(.34,.27),(.19,.54),(-.19,.54),(-.34,.27),(-.37,-.25)]
loft(airframe,[[(x*s,y*s,z) for x,y in body_outline] for s,z in [(.68,-.21),(.98,-.10),(1,.085),(.85,.18)]],
     [metal]+[metal]*8+['38505a']*8+['f4a953']*8+['f4a953'])
loft(airframe,[[(x*.73*s,y*.81*s,z) for x,y in body_outline] for s,z in [(1,.18),(.76,.23)]],'faf0da')
box(airframe,(0,-.08,.237),(.24,.49,.018),'394952')
for i in range(5):
    box(airframe,(0,-.24+i*.066,.254),(.18,.021,.016),'859597')
# Bow chevron and tail antenna distinguish the nose even viewed from above.
for side in [-1,1]:
    bar(airframe,(0,.366,.234),(side*.093,.255,.238),.017,red,5)
bar(airframe,(0,-.41,.15),(0,-.53,.37),.018,metal,6)
frustum(airframe,0,.34,-.30,.17,.17,.19,metal,12)
bar(airframe,(0,.40,-.25),(0,.55,-.25),.124,'293944',12)
bar(airframe,(0,.545,-.25),(0,.56,-.25),.076,'76adaf',12)
for side in [-1,1]:
    for sign in [-1,1]:
        xx,yy=side*.79,sign*.65
        bar(airframe,(side*.23,sign*.22,-.025),(xx,yy,.045),.073,metal,8,.058)
        bar(airframe,(side*.26,sign*.22,.017),(xx*.93,yy*.93,.081),.026,'ed9860',8)
        frustum(airframe,xx,yy,-.035,.105,.095,.192,'465c65',12)
        frustum(airframe,xx,yy,.097,.101,.101,.026,'ea785c' if side<0 else '8bd9c2',12)
        bar(airframe,(side*.25,sign*.22,-.095),(side*.37,sign*.34,-.36),.029,'445964',8)
        label=('F' if sign>0 else 'R')+('L' if side<0 else 'R')
        rotor=Mesh()
        frustum(rotor,0,0,-.012,.054,.044,.058,'9aabb0',10)
        # Each blade has a swept leading edge, a pitched root and an orange tip.
        for k in range(3):
            a=k*TAU/3+.16*sign*side
            def blade_point(radius,width,z):
                return (radius*cos(a)-width*sin(a),radius*sin(a)+width*cos(a),z)
            for near,far,wn,wf,colour in [(.042,.29,.024,.056,'31424b'),(.29,.367,.056,.041,'e78d4d')]:
                pts = [blade_point(r,w+off,z) for z in [-.003,.009] for r,w,off in
                       [(near,-wn,.16*near),(far,-wf,.16*far),(far,wf,.16*far),(near,wn,.16*near)]]
                loft(rotor,[pts[:4],pts[4:]],colour)
        rotor.finish('Rotor_'+label,vehicle,(xx,yy,.17))
    bar(airframe,(side*.37,-.45,-.36),(side*.37,.45,-.36),.036,'415660',8)
airframe.finish('Petrel_Airframe',vehicle)


def export(group, filename):
    bpy.ops.object.select_all(action='DESELECT')
    for obj in group.objects:
        obj.select_set(True)
    bpy.ops.export_scene.gltf(filepath=str(MODELS/filename),export_format='GLB',use_selection=True,
                              export_yup=True,export_extras=True,export_animations=False)


export(islands,'islands.glb')
export(vehicle,'petrel.glb')

# A real instance of the flight model is posed in the publication camera's foreground.
# The camera rig is separate from both exported collections.
scene.world = bpy.data.worlds.new('Clear maritime sky')
scene.world.use_nodes = True
nodes=scene.world.node_tree.nodes
links=scene.world.node_tree.links
background=nodes.get('Background')
background.inputs['Strength'].default_value=.85
coords=nodes.new('ShaderNodeTexCoord'); sep=nodes.new('ShaderNodeSeparateXYZ')
links.new(coords.outputs['Normal'],sep.inputs[0])
ramp=nodes.new('ShaderNodeValToRGB')
ramp.color_ramp.elements[0].color=linear('abd9e9')
ramp.color_ramp.elements[1].position=.75
ramp.color_ramp.elements[1].color=linear('5e95bf')
links.new(sep.outputs['Z'],ramp.inputs[0]); links.new(ramp.outputs[0],background.inputs['Color'])
# The publication camera sees a blue sky while the terrain receives soft ambient fill.
path_node=nodes.new('ShaderNodeLightPath')
sky=nodes.new('ShaderNodeBackground'); sky.inputs['Color'].default_value=linear('84c4e9')
# Softly banded cloud banks in the publication sky give the suspended isles a horizon.
stretch=nodes.new('ShaderNodeVectorMath');stretch.operation='MULTIPLY'
stretch.inputs[1].default_value=(1.9,1.9,5.2)
links.new(coords.outputs['Normal'],stretch.inputs[0])
noise=nodes.new('ShaderNodeTexNoise');noise.inputs['Scale'].default_value=3.9
noise.inputs['Detail'].default_value=4;noise.inputs['Roughness'].default_value=.56
links.new(stretch.outputs[0],noise.inputs['Vector'])
cloud=nodes.new('ShaderNodeValToRGB')
cloud.color_ramp.elements[0].position=.40;cloud.color_ramp.elements[0].color=linear('84bcdc')
cloud.color_ramp.elements[1].position=.65;cloud.color_ramp.elements[1].color=linear('dbe6e8')
cloud.color_ramp.elements.new(.55).color=linear('b1d2e2')
links.new(noise.outputs['Fac'],cloud.inputs[0])
# Hide cloud noise towards the zenith and let it gather over the distant drop.
haze=nodes.new('ShaderNodeMapRange')
haze.inputs['From Min'].default_value=-.14;haze.inputs['From Max'].default_value=.32
haze.inputs['To Min'].default_value=.08;haze.inputs['To Max'].default_value=1
links.new(sep.outputs['Z'],haze.inputs[0])
sky_mix=nodes.new('ShaderNodeMixRGB')
sky_mix.inputs[1].default_value=linear('86bfdc')
links.new(haze.outputs[0],sky_mix.inputs[0]);links.new(cloud.outputs[0],sky_mix.inputs[2])
links.new(sky_mix.outputs[0],sky.inputs['Color'])
sky.inputs['Strength'].default_value=1.18
mix=nodes.new('ShaderNodeMixShader')
links.new(path_node.outputs['Is Camera Ray'],mix.inputs[0])
links.new(background.outputs[0],mix.inputs[1]); links.new(sky.outputs[0],mix.inputs[2])
links.new(mix.outputs[0],nodes.get('World Output').inputs['Surface'])
light=bpy.data.lights.new('Sunlit cloud break','SUN'); sun=bpy.data.objects.new(light.name,light)
studio.objects.link(sun); sun.rotation_euler=(.52,-.66,-.36);light.energy=4.0;light.angle=.17
light.color=(1,.88,.74)
camdata=bpy.data.cameras.new('Meridian / aerial approach')
cam=bpy.data.objects.new(camdata.name,camdata); studio.objects.link(cam)
cam.location=(-27,66,37.5); aim=Vector((3.5,105,31.5)); cam.rotation_euler=(aim-cam.location).to_track_quat('-Z','Y').to_euler()
camdata.lens=33;camdata.clip_end=340;scene.camera=cam
orientation=cam.rotation_euler.to_quaternion()
instance=bpy.data.objects.new('Petrel • cover pose',None); studio.objects.link(instance)
instance.instance_type='COLLECTION';instance.instance_collection=vehicle
instance.location=cam.location+orientation@Vector((3.38,-.99,-11.5))
instance.rotation_mode='QUATERNION'
instance.rotation_quaternion=orientation@Quaternion((0,0,1),-.26)@Quaternion((1,0,0),-.87)
bpy.context.view_layer.layer_collection.children[vehicle.name].exclude=True
scene.render.engine='CYCLES';scene.cycles.samples=24;scene.cycles.use_denoising=True
scene.view_settings.view_transform='AgX';scene.view_settings.look='AgX - Medium High Contrast';scene.render.resolution_x=720;scene.render.resolution_y=420;scene.render.resolution_percentage=100
for area in bpy.context.screen.areas:
    if area.type=='VIEW_3D':
        area.spaces.active.region_3d.view_perspective='CAMERA'
        area.spaces.active.shading.color_type='VERTEX'
        area.spaces.active.overlay.show_overlays=False
bpy.ops.object.select_all(action='DESELECT')
bpy.ops.wm.save_as_mainfile(filepath=str(SOURCE/'Meridian_Archipelago.blend'),compress=True)
if '--preview' in sys.argv:
    scene.render.image_settings.file_format='WEBP'
    scene.render.image_settings.quality=90
    scene.render.filepath=str(SOURCE.parents[1]/'src/images/sky-islands.webp')
    bpy.ops.render.render(write_still=True)
