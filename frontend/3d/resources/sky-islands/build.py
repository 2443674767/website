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


def lighthouse(m,x,y,h):
    frustum(m,x,y,h,2.45,2.45,.52,'b8a48a',16)
    for i,colour in enumerate([chalk,red,chalk,red,chalk]):
        frustum(m,x,y,h+.50+i*1.32,1.73-i*.14,1.73-(i+1)*.14,1.32,colour,16)
    for z,r,hh,c in [(7.08,1.55,.28,metal),(7.38,1.05,1.36,'ffca72'),(8.71,1.49,.20,metal)]:
        frustum(m,x,y,h+z,r,r,hh,c,16)
    for i in range(12):
        a=TAU*i/12
        frustum(m,x+cos(a),y+sin(a),h+7.39,.045,.045,1.35,metal,6)
        xx,yy=x+1.45*cos(a),y+1.45*sin(a)
        end=(x+1.45*cos(a+TAU/12),y+1.45*sin(a+TAU/12),h+7.95)
        bar(m,(xx,yy,h+7.40),(xx,yy,h+7.95),.042,metal,5)
        bar(m,(xx,yy,h+7.95),end,.055,metal,5)
    frustum(m,x,y,h+8.90,1.55,.15,.96,red,16)
    frustum(m,x,y,h+9.86,.08,.025,.61,metal,8)
    for z in [1.1,4.35,6]:
        box(m,(x,y-(1.7-z*.1),h+z),(.42,.22,.7),metal)


def hut(m,x,y,h):
    box(m,(x,y,h+.93),(3.4,2.5,1.86),chalk)
    # Roof ridge and bargeboards run east-west, giving a recognisable gable at either end.
    verts = [(x+dx,y+dy,h+dz) for dx in [-1.92,1.92] for dy,dz in [(-1.52,1.78),(1.52,1.78),(0,2.9)]]
    m.add(verts,[(2,1,0),(3,4,5),(0,1,4,3),(1,2,5,4),(2,0,3,5)],'b96145')
    for dx in [-1.1,.9]:
        box(m,(x+dx,y-1.26,h+1),(.63,.08,.69),metal)
    box(m,(x,y-1.265,h+.67),(.62,.08,1.34),'657d76')
    box(m,(x+1.1,y+.19,h+2.76),(.40,.42,1.12),sandstone[0])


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


def windmill(m,x,y,h):
    frustum(m,x,y,h,2,1.12,4.9,chalk,10)
    frustum(m,x,y,h+4.9,1.56,.13,1.18,'416773',10)
    hub=Vector((x,y-1.28,h+4.65))
    for i in range(4):
        t=.38+i*pi/2; along=Vector((cos(t),0,sin(t))); wide=Vector((-sin(t),0,cos(t)))
        bar(m,hub,hub+along*3.95,.085,wood,6)
        for r in [1.25,1.73,2.21,2.69,3.17,3.65]:
            p=hub+along*r; w=.23+.12*r
            m.add([p,p+along*.39,p+along*.39+wide*w,p+wide*w],[(0,1,2,3),(3,2,1,0)],'f2dba9')
    bar(m,(x,y-1.46,h+4.65),(x,y-1.21,h+4.65),.28,red)


def observatory(m,x,y,h):
    frustum(m,x,y,h,2.9,2.7,1.35,'e3ccab',16)
    for i in range(5):
        a=i*pi/10;b=(i+1)*pi/10
        frustum(m,x,y,h+1.35+2.75*sin(a),2.75*cos(a),max(.02,2.75*cos(b)),2.75*(sin(b)-sin(a)),'569394' if i%2 else '5fa1a0',16)
    for i in range(8):
        t=i*TAU/8
        box(m,(x+2.74*cos(t),y+2.74*sin(t),h+.8),(.08,.58,.52),metal,t)
    bar(m,(x,y,h+4.1),(x+.6,y+.22,h+5.5),.15,metal)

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
    elif name == 'Beacon_Head':
        lighthouse(detail,x-1,y+1,h+.09)
        hut(detail,x+3.45,y-1.6,h+.09)
        path(detail,[(x-1,y-1),(x+1,y-3.5),(x+4.8,y-3.5),(x+7,y+3.3)],h)
    elif name == 'Mill_Hill':
        windmill(detail,x+.5,y+.4,h+.09)
    elif name == 'Atlas_Observatory':
        observatory(detail,x,y,h+.09)
    elif name == 'Copper_Arch':
        arch(detail,(x-5.6,y),(x+5.6,y),h,7.1,1.37,2.35)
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
        if name in ['Mill_Hill','Beacon_Head'] and xx>x and yy<y:
            continue
        if i%3==0:
            boulder=rng.uniform(.35,.85)
            frustum(detail,xx,yy,h-.02,boulder,boulder*.63,boulder*.65,'839488',6,a,.7)
        else:
            tree=broadleaf if name in ['Beacon_Head','Copper_Arch','Leeward_Skerry'] and i%4<2 else pine
            tree(detail,xx,yy,h+.04,rng.uniform(1.5,3.6))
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


def pavilion_roof(m,x,y,z,width,depth,height,tiles):
    """A hipped roof with swept corners, a raised ridge and gilded hip rafters."""
    outer = [(-1,-1),(0,-1),(1,-1),(1,0),(1,1),(0,1),(-1,1),(-1,0)]
    rings = []
    for sx,sy,level,corner in [(1,1,0,.18),(.97,.97,.095,.18),(.72,.66,.22,.07),(.46,.02,1,0)]:
        rings.append([(x+u*width*.5*sx,y+v*depth*.5*sy,z+height*(level+corner*abs(u*v)))
                      for u,v in outer])
    loft(m,rings,[tiles[0]]+[gold]*8+[tiles[0]]*8+[tiles[1]]*8+[tiles[1]])
    for index in [0,2,4,6]:
        for a,b in zip(rings[1:],rings[2:]):
            bar(m,a[index],b[index],.075,gold,5)
        a = rings[1][index]
        u,v = outer[index]
        bar(m,a,(a[0]+.26*u,a[1]+.26*v,a[2]+.32),.09,gold,5,.025)
    bar(m,(x-width*.24,y,z+height+.05),(x+width*.24,y,z+height+.05),.12,gold,7)


def hall(m,x,y,z,width,depth,height,tiles=(jade,'356c72'),columns=vermilion):
    box(m,(x,y,z+.18),(width,depth,.36),ivory)
    for u in [-.39,0,.39]:
        for v in [-.34,.34]:
            xx, yy = x+u*width,y+v*depth
            frustum(m,xx,yy,z+.36,.23,.19,height-.36,columns,8)
            frustum(m,xx,yy,z+height-.42,.32,.38,.26,gold,8)
    box(m,(x,y,z+height-.1),(width,depth,.34),columns)
    pavilion_roof(m,x,y,z+height,width*1.33,depth*1.38,height*.7,tiles)


def crystal_gate(m):
    for height,r,tone in [(0,4.3,'b8cec7'),(.3,3.8,'d5dcd0'),(.55,3.35,ivory)]:
        frustum(m,0,1,height,r,r,.28,tone,12,pi/12)
    for side in [-1,1]:
        profile(m,side*3.45,1,.5,[(0,.92),(.5,.72),(1.8,.50),(2.0,.78)], [ink,jade,gold],8)
        for dx,dy,height,r in [(0,.2,5.2,.68),(.84,.55,3.6,.53),(.77,-.44,2.8,.38)]:
            jewel(m,side*(3.28+dx),1+dy,1,r,height,['64c9bd','348993','a2efdd'],side*.24)
    hoop(m,(0,1.15,5.65),3.58,.32,'3d777d',sides=32)
    hoop(m,(0,.94,5.65),3.6,.105,gold,sides=32)
    for j in range(9):
        a=(j+1)*pi/10
        xx,zz=3.64*cos(a),5.65+3.64*sin(a)
        bar(m,(xx,1.12,zz),(xx+.59*cos(a),1.12,zz+.59*sin(a)),.14,gold,5,.02)
    jewel(m,0,1.14,9.17,.48,1.65,['6cd4ca','4296a5','cdf8e0'],0)


def lancet(m,x,y,z,w,h):
    outline=[(-.5,0),(.5,0),(.5,.62),(.35,.84),(0,1),(-.35,.84),(-.5,.62)]
    points=[(x+u*w,y,z+v*h) for u,v in outline]
    m.add(points,[tuple(range(len(points)))],'486882')
    for a,b in zip(points,points[1:]+points[:1]):
        bar(m,a,b,.063,gold,5)
    bar(m,(x,y-.02,z+.12),(x,y-.02,z+h*.85),.045,'a5d8d7',5)
    bar(m,(x-w*.45,y-.02,z+h*.55),(x+w*.45,y-.02,z+h*.55),.045,'a5d8d7',5)


def archive(m):
    # Two reading galleries and a turret frame the recessed, vaulted entrance.
    for z,w,d,height in [(0,8,4.7,3.3),(3.3,7,4.1,2.9)]:
        box(m,(0,1.5,z+height*.5),(w,d,height),'d6c3ae')
        box(m,(0,1.5,z+height-.1),(w+.4,d+.4,.28),ivory)
        for dx in [-.32,0,.32]:
            lancet(m,dx*w,1.5-d/2-.03,z+.35,1.35,height-.6)
    for x in [-4,4]:
        profile(m,x,.15,0,[(0,1.37),(.4,1.23),(5.2,1.1),(5.4,1.45),(5.7,1.45)],
                [ivory,'c4b6b0',gold,ivory],8)
        frustum(m,x,.15,5.7,1.65,.03,3.55,slate,8)
        jewel(m,x,.15,9.13,.20,.60,[gold,ivory],0)
        lancet(m,x,-1.03,2,.68,1.7)
    pavilion_roof(m,0,1.5,6.2,8.2,5,2.7,('605877','805c7c'))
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
                box(m,(sign*(1.03+.24*k),-.89,.73+tier*.78),(.21,.17,.63-.05*(k%3)),tone)
                box(m,(sign*(1.03+.24*k),-1,.56+tier*.78),(.18,.035,.06),gold)
            box(m,(sign*1.53,-.96,.36+tier*.78),(1.47,.35,.13),wood)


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
    # White Jade Capital: a stair procession climbs to a three-roofed Daoist hall.
    for i in range(11):
        height=.30*(i+1)
        box(m,(0,-5.85+i*.46,height/2),(4.0,.49,height),'f7eed8' if i%2==0 else 'd9dfd5')
        for side in [-1,1]:
            if i%3==0:
                profile(m,side*2.14,-5.85+i*.46,height,[(0,.26),(.88,.21),(1.04,.29)], [ivory,gold],8)
    for side in [-1,1]:
        bar(m,(side*2.14,-5.85,1.23),(side*2.14,-1.55,4.02),.13,ivory)
    box(m,(0,2.1,1.62),(8.5,6.4,3.24),'d9dcd4')
    box(m,(0,2.1,3.27),(9.1,6.8,.34),ivory)
    hall(m,0,2.1,3.45,7.45,5.4,3.2,('468b8c','337981'),'c0aa86')
    hall(m,0,2.1,8.14,4.63,3.5,2.35,('578e91','42767f'),'e4d6b5')
    hall(m,0,2.1,11.51,2.3,2.35,1.72,('619d9b','427783'),'d2ba92')
    # The inner sanctuary sits within the colonnade, behind the front pillars.
    box(m,(0,2.54,5.0),(4.46,2.84,2.94),'cd9d7f')
    box(m,(0,1.08,4.92),(1.71,.14,2.63),'53777c')
    for x in [-1.63,1.63]:
        box(m,(x,1.08,5.0),(.95,.13,1.35),'708e8c')
        for k in [-.30,0,.30]:
            box(m,(x+k,.99,5.0),(.044,.07,1.32),ivory)
        for k in [-.37,.04,.45]:
            box(m,(x,.99,5.0+k),(.93,.07,.044),ivory)
    for x in [-.83,.83]:
        box(m,(x,.99,4.92),(.094,.08,2.66),gold)
    box(m,(0,1.02,6.34),(1.90,.16,.29),ink)
    for x in [-2.84,2.84]:
        lantern(m,x,-.30,4.64,.71)
    for x in [-1.6,1.6]:
        box(m,(x,2.1,9.18),(.10,1.62,1.52),ivory)
    box(m,(0,2.54,9.17),(2.92,1.73,1.73),'b4c6bf')
    for x in [-.92,0,.92]:
        box(m,(x,1.65,9.20),(.55,.13,1.16),'698d8f')
    jewel(m,0,2.1,14.44,.28,1.15,[gold,ivory],0)
    for side in [-1,1]:
        hall(m,side*6.16,.9,.12,2.45,2.6,2.16,('559a97','437d85'),'cdb995')
        for i in range(3):
            x=side*(2.98+i*1.35)
            frustum(m,x,-1.34,3.4,.12,.11,.95,ivory,8)
        bar(m,(side*2.8,-1.34,4.15),(side*4.50,-1.34,4.15),.092,ivory)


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


# All distances are in metres. The near gate frames the departure heading. The
# higher palace and armillary rise above the pre-existing maritime relay.
realms = [
    ('intro',         3,  -1,  2.4,  8, 7.2, 12, crystal_gate),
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
        if key in ['information','wigs','chat']:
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
