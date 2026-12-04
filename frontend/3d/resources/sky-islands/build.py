"""Build the floating maritime relay and its survey quadcopter in Blender.

Run Blender in background mode with --python build.py. Add -- --preview to
render the home-page card into src/images/sky-islands.webp. Scene units are metres.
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


def island(name, x, y, h, rx, ry, depth):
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
    for palette in [cliff,cliff,cliff,sandstone,['e1c6a0','c6ac92'],sandstone,['607350','647c50'],grass]:
        colours.extend(rng.choice(palette) for _ in angles)
    colours.append(grass[1])
    # Partition turf into triangles for gentle colour changes, retaining a flat landmark deck.
    loft(m,rings,colours)
    m.faces.pop(); m.colours.pop()
    rim = rings[-1]
    for i in range(count):
        m.add([(x+.2*rx,y,h+.08),rim[i],rim[(i+1)%count]],[(0,1,2)],rng.choice(grass))
    for _ in range(int(rx*.8)):
        a = rng.uniform(0,TAU); r = rng.uniform(.52,.83)
        xx, yy = x+rx*r*cos(a), y+ry*r*sin(a)
        shard = rng.uniform(.45,1.1)*max(1,rx/8)
        frustum(m,xx,yy,h-depth*.75,shard*.09,shard,depth*rng.uniform(.38,.58),rng.choice(cliff),5,a)
    m.finish(name,islands)


def pine(m,x,y,h,size):
    frustum(m,x,y,h-.12,size*.075,size*.05,size*.42,wood,7)
    for k,(start,r,height) in enumerate([(.20,.31,.56),(.42,.25,.46),(.61,.17,.42)]):
        tone = rng.choice([['396963','3f7166'],['4c8068','54846d'],['63916e','609774']][k])
        frustum(m,x,y,h+size*start,size*r,.009,size*height,tone,8,k*.21)


def broadleaf(m,x,y,h,size):
    frustum(m,x,y,h-.08,size*.054,size*.026,size*.68,'7f6b57',7)
    for dx,dy,dz,r in [(-.19,0,.56,.29),(.18,.02,.66,.27),(0,.06,.79,.31)]:
        bar(m,(x,y,h+size*.39),(x+dx*size,y+dy*size,h+size*dz),size*.038,wood,6)
        xx,yy=x+dx*size,y+dy*size
        frustum(m,xx,yy,h+size*(dz-.13),r*size*.58,r*size,.17*size,'c1884e',7)
        frustum(m,xx,yy,h+size*(dz+.04),r*size,r*size*.48,.18*size,'dfa85d',7)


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
mix=nodes.new('ShaderNodeMixShader')
links.new(path_node.outputs['Is Camera Ray'],mix.inputs[0])
links.new(background.outputs[0],mix.inputs[1]); links.new(sky.outputs[0],mix.inputs[2])
links.new(mix.outputs[0],nodes.get('World Output').inputs['Surface'])
light=bpy.data.lights.new('Sunlit cloud break','SUN'); sun=bpy.data.objects.new(light.name,light)
studio.objects.link(sun); sun.rotation_euler=(.52,-.66,-.36);light.energy=3.1;light.angle=.17
camdata=bpy.data.cameras.new('Meridian / aerial approach')
cam=bpy.data.objects.new(camdata.name,camdata); studio.objects.link(cam)
cam.location=(-20,-34,18.8); aim=Vector((-.8,14.6,5.0)); cam.rotation_euler=(aim-cam.location).to_track_quat('-Z','Y').to_euler()
camdata.lens=33;scene.camera=cam
orientation=cam.rotation_euler.to_quaternion()
instance=bpy.data.objects.new('Petrel • cover pose',None); studio.objects.link(instance)
instance.instance_type='COLLECTION';instance.instance_collection=vehicle
instance.location=cam.location+orientation@Vector((2.0,-.67,-7.6))
instance.rotation_mode='QUATERNION'
instance.rotation_quaternion=orientation@Quaternion((0,0,1),-.48)@Quaternion((1,0,0),-.63)
bpy.context.view_layer.layer_collection.children[vehicle.name].exclude=True
scene.render.engine='CYCLES';scene.cycles.samples=24;scene.cycles.use_denoising=True
scene.view_settings.view_transform='AgX';scene.render.resolution_x=720;scene.render.resolution_y=420;scene.render.resolution_percentage=100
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
