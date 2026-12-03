import bpy, numpy as np, math, random, json, sys
from mathutils import Vector
from pathlib import Path
from math import pi,sin,cos
from collections import defaultdict
import os
sys.path.insert(0,str(Path(__file__).resolve().parent))
from landmarks import add_landmarks
D=Path(os.environ['TIDECAPE_WORK'])
OUT=Path(__file__).resolve().parent
ASSETS=OUT.parents[1]/'src/race/tidecape/assets'
ASSETS.mkdir(parents=True,exist_ok=True)
MODEL=OUT.parents[1]/'static/models/tidecape/island.glb'
MODEL.parent.mkdir(parents=True,exist_ok=True)
(ASSETS/'route.json').write_bytes((D/'route.json').read_bytes())
random.seed(9318); rng=np.random.default_rng(912)
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version=0
sc=bpy.context.scene;sc.unit_settings.system='METRIC'
S=np.load(D/'route.npy'); A=np.load(D/'land.npz'); P=S[:,:2];N=len(P);T=S[:,3:5];L=S[:,5:7]; z=S[:,2];bank=S[:,7]; curv=S[:,8]
data=json.loads((D/'route.json').read_text());scale=data['scale']
def lin(n):
 n=int(n,16)/255;return n/12.92 if n<=.04045 else ((n+.055)/1.055)**2.4
mats={}
def mat(name,h,rough=.85,metal=0):
 m=bpy.data.materials.new(name);m.use_nodes=True;m.diffuse_color=tuple(lin(h[k:k+2]) for k in (0,2,4))+(1,)
 bs=m.node_tree.nodes.get('Principled BSDF');bs.inputs['Base Color'].default_value=m.diffuse_color;bs.inputs['Roughness'].default_value=rough;bs.inputs['Metallic'].default_value=metal;mats[name]=m
for n,h in {'Road':'444d53','Verge':'b9ab8c','Edge':'f9f0cf','Signal':'ec6349','White':'f3eee2','Deep':'16353c','Black':'273333','Rail':'a8b5ac','Roof':'408783','Window':'37616b','Concrete':'a7ada0','Timber':'a77655','Meadow0':'8ba55d','Meadow1':'a2ae6f','Upland0':'849973','Upland1':'8da383','Granite0':'9aa59b','Granite1':'83978e','Sand0':'cfbfa1','Sand1':'d6c7aa','Sea':'378d9b','Foam':'cce3d5','Pine0':'30594e','Pine1':'40765f','Pine2':'52816a','Bark':'6b6a52','Rock':'889990','Light':'ffc980','Blue':'427ea1','Atlas':'ffffff','Snow':'edece3','Ridge':'596c71','Ochre':'cf8e44','Gold':'e9b450','Scarlet':'b35e3a','Steel':'af4932','Tunnel':'515d64','Lamp':'ffe5ac'}.items():mat(n,h)
atlas=mats['Atlas'];bs=atlas.node_tree.nodes.get('Principled BSDF');img=atlas.node_tree.nodes.new('ShaderNodeTexImage');img.image=bpy.data.images.load(str(D/'panels.png'));img.image.pack();atlas.node_tree.links.new(img.outputs['Color'],bs.inputs['Base Color'])
roadmat=mats['Road']
asphalt=roadmat.node_tree.nodes.new('ShaderNodeTexImage');asphalt.image=bpy.data.images.load(str(D/'asphalt.jpg'));asphalt.image.pack()
roadmat.node_tree.links.new(asphalt.outputs['Color'],roadmat.node_tree.nodes.get('Principled BSDF').inputs['Base Color'])
collections={}
def coll(n):
 if n not in collections:
  c=bpy.data.collections.new(n);sc.collection.children.link(c);collections[n]=c
 return collections[n]
def objectmesh(name,v,f,materials,inds,group):
 me=bpy.data.meshes.new(name);me.from_pydata(v,[],f);me.materials.clear()
 for m in materials:me.materials.append(mats[m])
 me.polygons.foreach_set('material_index',list(inds));me.update()
 ob=bpy.data.objects.new(name,me);coll(group).objects.link(ob);return ob
class Batch:
 def __init__(self):self.v=[];self.f=[];self.mi=[];self.ms=[];self.uv=[]
 def add(self,v,faces,m,uv=None):
  if m not in self.ms:self.ms.append(m)
  st=len(self.v);self.v.extend(v)
  for face in faces:
   self.f.append(tuple(st+i for i in face));self.mi.append(self.ms.index(m))
   if uv:self.uv.extend(uv)
 def finish(self,name,group):
  ob=objectmesh(name,self.v,self.f,self.ms,self.mi,group)
  if self.uv:
   lay=ob.data.uv_layers.new(name='UVMap');lay.data.foreach_set('uv',np.array(self.uv,dtype='f').ravel())
  return ob
buckets=defaultdict(Batch)
def batch(n):return buckets[n]
def at(i,w=0,h=0):
 i=i%N;return (*tuple(P[i]+L[i]*w),z[i]+bank[i]*w+h)
def strip(name,lo,hi,offset,material,ids=None):
 ids=list(range(N)) if ids is None else list(ids)
 b=batch(name)
 # Use shared vertices around the loop. Segments can use independent materials.
 inds=sorted(set(ids)|{(i+1)%N for i in ids});look={i:k for k,i in enumerate(inds)}
 start=len(b.v)
 for i in inds:
  b.v.extend([at(i,lo,offset),at(i,hi,offset)])
 for i in ids:
  j=(i+1)%N; a=start+2*look[i];c=start+2*look[j]
  m=material(i) if callable(material) else material
  if m not in b.ms:b.ms.append(m)
  b.f.extend([(a,c,c+1),(a,c+1,a+1)]);b.mi.extend([b.ms.index(m)]*2)
strip('01_DriveSurface',-6.8,6.8,0,'Road')
strip('02_GravelAprons',-9.27,-6.8,-.035,'Verge');strip('02_GravelAprons',6.8,9.27,-.035,'Verge')
for sign in [-1,1]:
 strip('03_WhiteEdgeLines',sign*6.54-.095,sign*6.54+.095,.022,'Edge')
 ids=[i for i in range(N) if curv[i]*sign>.0030 or (curv[i]*sign<-.008 and i%140<44)]
 strip('04_RumbleStrips',min(sign*6.83,sign*8.05),max(sign*6.83,sign*8.05),.05,lambda i:'Signal' if i%2 else 'White',ids)
def cube(n,p,d,m,ang=0):
 x,y,h=p;dx,dy,dz=np.array(d)/2;c=cos(ang);s=sin(ang)
 v=[(x+a*c-b*s,y+a*s+b*c,h+k) for k in [-dz,dz] for a,b in [(-dx,-dy),(dx,-dy),(dx,dy),(-dx,dy)]]
 batch(n).add(v,[(3,2,1,0),(4,5,6,7),(0,1,5,4),(1,2,6,5),(2,3,7,6),(3,0,4,7)],m)
def frustum(n,p,r0,r1,h,m,sides=8,phase=0,ax=1,ay=1):
 x,y,b=p; v=[(x+r*ax*cos(i*2*pi/sides+phase),y+r*ay*sin(i*2*pi/sides+phase),b+dz) for dz,r in [(0,r0),(h,r1)] for i in range(sides)]
 batch(n).add(v,[tuple(reversed(range(sides))),tuple(range(sides,sides*2))]+[(i,(i+1)%sides,(i+1)%sides+sides,i+sides) for i in range(sides)],m)
def rail(ids,w,name):
 for h in [.52,.82]:
  b=batch(name);ids=list(ids)
  for i in ids:
   j=(i+1)%N;a=at(i,w,h);c=at(j,w,h);b.add([a,c,(c[0],c[1],c[2]+.15),(a[0],a[1],a[2]+.15)],[(0,1,2,3)],'Rail')
 for i in ids[::2]:
  a=at(i,w,.30);cube(name,a,(.17,.22,1.35),'Concrete')
for side in [-1,1]:
 ids=[i for i in range(N) if (curv[i]*side<-.0017 or (side==-1 and .05<i/N<.44) or (.51<i/N<.58)) and not (i/N<.072 and side==-1)]
 rail(ids,side*9.1,'05_Armco')
# Geometric checker stripe and asymmetric starting grid boxes.
def localbox(n,i,u,w,h,size,m):
 pos=at(i,w,h);cube(n,(pos[0]+u*T[i,0],pos[1]+u*T[i,1],pos[2]),size,m,math.atan2(T[i,1],T[i,0]))
for a in range(3):
 for j in range(20):localbox('06_GridPaint',0,(a-1)*.66,(j-9.5)*.66,.037,(.66,.66,.035),'White' if (a+j)%2 else 'Black')
for j in range(12):
 i=(-3-j*2)%N; w=(1 if j%2 else -1)*3;localbox('06_GridPaint',i,0,w,.035,(.16,2.65,.04),'White')
 for s in [-1,1]:localbox('06_GridPaint',i,-.55,w+s*1.26,.035,(1.15,.12,.04),'White')
v=A['verts'];tri=A['faces'];tone=A['tone'];names=['Meadow0','Meadow1','Upland0','Upland1','Granite0','Granite1','Sand0','Sand1']
mi=tone*2+(rng.random(len(tone))<.24);names.extend(['Ridge','Snow','Ochre'])
centres=v[tri].mean(axis=1)
mi[(tone==2)&(centres[:,2]>220)]=8
mi[centres[:,2]>355+20*np.sin(centres[:,0]*.023)]=9
mi[(tone==1)&(centres[:,0]<-400)&(centres[:,1]<120)]=10
land=objectmesh('07_IslandTopography',v,tri,names,mi,'02 • Island')
from mathutils.bvhtree import BVHTree
tree=BVHTree.FromPolygons(v.tolist(),tri.tolist(),all_triangles=True)
def ground(x,y):
 hit=tree.ray_cast((x,y,500),(0,0,-1),1000)[0];return hit.z if hit else -2
cube('08_Ocean',(0,0,-4.1),(20000,20000,6),'Sea')
for k,p in enumerate(A['shore']):
 q=A['shore'][(k+1)%len(A['shore'])]; e=q-p;perp=np.array([e[1],-e[0]])/np.linalg.norm(e)
 for off,width in [(5,1.1),(14,.75)]:
  if random.random()<.48:continue
  a=p+perp*off;e2=p+(q-p)*random.uniform(.45,.98)+perp*off
  batch('09_Surf').add([(*a,-.98),(*e2,-.98),(*(e2+perp*width),-.98),(*(a+perp*width),-.98)],[(0,1,2,3)],'Foam')
# Terrain-populated forest bands leave a clear verge and an open paddock.
from mathutils.kdtree import KDTree
kd=KDTree(N)
for i,p in enumerate(P):kd.insert((*p,0),i)
kd.balance()
for j in range(5400):
 fi=random.randrange(len(tri));vs=v[tri[fi]];bary=rng.dirichlet([1.5]*3);x,y,h=bary@vs
 if h<9 or h>216 or tone[fi]>1:continue
 _,ii,d=kd.find((x,y,0))
 if d<18 or (abs(y/scale+585)<66 and -620<x/scale<525):continue
 density=sin(x*.009+y*.006)+.65*cos(y*.016-x*.002)
 if density<-.64 or (density<.3 and random.random()<.5):continue
 if x < -270 and y < 150 and random.random()<.76:
  radius=random.uniform(2.2,4.3)
  frustum('10_AutumnGrove',(x,y,h-.3),.40,.24,4.5,'Bark',6)
  frustum('10_AutumnGrove',(x,y,h+2.7),radius*.7,radius,3,random.choice(['Scarlet','Ochre']),7)
  frustum('10_AutumnGrove',(x,y,h+5.7),radius,radius*.29,3.8,random.choice(['Ochre','Gold']),7)
  continue
 H=random.uniform(7,17);r=H*random.uniform(.17,.245);a=random.random()*6
 frustum('10_CoastalPines',(x,y,h-.5),H*.035,H*.027,H*.32,'Bark',5,a)
 frustum('10_CoastalPines',(x,y,h+H*.16),r,r*.08,H*.61,random.choice(['Pine0','Pine1']),6,a)
 frustum('10_CoastalPines',(x,y,h+H*.47),r*.74,.05,H*.57,random.choice(['Pine1','Pine2']),6,a+.31)
for _ in range(580):
 fi=random.randrange(len(tri))
 if tone[fi]!=2 and random.random()<.84:continue
 x,y,h=v[tri[fi]].mean(axis=0);_,ii,d=kd.find((x,y,0))
 if d<21 or h<1:continue
 r=random.uniform(2,9);frustum('11_GraniteOutcrops',(x,y,h-r*.35),r,r*.40,r*random.uniform(.6,1.14),'Rock',6,random.random()*pi,1.3,.84)
# Rocks offshore in the bay and along the ocean-side horizon.
for cx,cy,r in [(1130,-34,42),(1157,151,28),(1020,-461,35),(945,756,49),(-932,-635,25),(-1112,553,40),(410,-770,17)]:
 for j in range(5):
  x=cx*scale+random.uniform(-r,r);y=cy*scale+random.uniform(-r,r);rr=r*random.uniform(.3,.95)
  frustum('11_GraniteOutcrops',(x,y,-3),rr,rr*.33,rr*random.uniform(.55,1.2),'Granite1',7,j,1.25,.78)
# Pit straight frontage faces the road.
for j in range(10):
 x=(-418+j*27)*scale;y=-585*scale-29;h=20
 cube('12_PitComplex',(x,y,h-.70),(34,27,1.3),'Concrete')
 cube('12_PitComplex',(x,y,h+3.3),(32,18,6.6),'White')
 for dx in [-10,0,10]:
  cube('12_PitComplex',(x+dx,y+9.1,h+2.2),(8.6,.28,4.3),'Window')
  cube('12_PitComplex',(x+dx,y+8.8,h+5.25),(8.6,.8,.52),'Signal')
 cube('12_PitComplex',(x,y,h+7),(34,21,.85),'Roof')
 if j==4:
  cube('12_PitComplex',(x,y,h+10.1),(25,13,6),'Window');cube('12_PitComplex',(x,y,h+13.25),(28,16,.60),'White')
for j in range(6):
 x=(25+j*57)*scale; y=-585*scale+24; h=ground(x,y)
 for k in range(6):
  cube('13_MainGrandstand',(x,y+k*2,h+.48+k*.51),(63,2.05,.95+k*.65),'Concrete')
  cube('13_MainGrandstand',(x,y+k*2,h+1.14+k*.835),(61,.8,.37),'Signal' if (j+k)%4==0 else 'Roof')
 for dx in [-27,0,27]:cube('13_MainGrandstand',(x+dx,y+10,h+5.8),(.45,.45,11.6),'Deep')
 cube('13_MainGrandstand',(x,y+3,h+11.4),(66,20,.76),'White')
def panel(i,w,h,width,height,tile,name='14_TrackSignFaces'):
 # Local right points toward the viewer's right when approaching along the course.
 p=np.array(at(i,w,h));right=np.r_[-L[i],0];up=np.array([0,0,1])
 vv=[p+right*xx+up*yy for xx,yy in [(-width/2,0),(width/2,0),(width/2,height),(-width/2,height)]]
 bot=1-(tile+1)/12+.001;top=1-tile/12-.001
 batch(name).add(vv,[(0,1,2,3)],'Atlas',[(0,bot),(1,bot),(1,top),(0,top)])
for w in [-8.85,8.85]:
 localbox('15_GantryAndSigns',0,0,w,3.25,(.95,.95,6.5),'Deep');localbox('15_GantryAndSigns',0,0,w,.5,(1.45,1.45,1.2),'Concrete')
localbox('15_GantryAndSigns',0,.15,0,7.1,(.80,19.1,2.5),'Deep');panel(0,0,5.87,18.8,2.46,0)
# Move face to the approach side of its girder.
for k in range(4):
 point=batch('14_TrackSignFaces').v[k];point[:2]-=T[0]*.36
for w in [-1.3,-.65,0,.65,1.3]:localbox('15_GantryAndSigns',0,-.39,w,5.57,(.43,.43,.43),'Light')
sectors=[0,.137,.305,.456,.64,.828]
for j,f in enumerate(sectors):
 i=int(N*f)+(12 if j==0 else 0);panel(i,-10.6,1.2,4.8,1.65,j+1)
 for w in [-12,-9.2]:localbox('15_GantryAndSigns',i,0,w,.58,(.15,.15,1.45),'Rail')
for apex in np.load(D/'peaks.npy'):
 f=apex/N; side=-1 if curv[apex]>0 else 1
 for di in [-2,0,2]:
  i=(apex+di)%N; w=side*11.1
  localbox('15_GantryAndSigns',i,0,w,1.44,(.18,1.72,.87),'Deep')
  localbox('15_GantryAndSigns',i,0,w,.46,(.15,.15,.99),'Rail')
  direction=1 if curv[apex]>0 else -1
  origin=np.array(at(i,w,1.44));origin[:2]-=T[i]*.106
  points=[]
  for lateral,up in [(-.53,.33),(.02,.33),(.51,0),(.02,-.33),(-.53,-.33),(-.03,0)]:
   points.append(origin+np.r_[L[i]*lateral*direction,up])
  batch('15_GantryAndSigns').add(points,[(0,1,2,5),(5,2,3,4)],'Edge')
 for j,metres in enumerate([150,100,50]):
  i=(int(f*N)-round(metres/4))%N;panel(i,-9.9,.8,2.3,1.20,7+j);localbox('15_GantryAndSigns',i,0,-9.9,.4,(.14,.16,.96),'Rail')
# Coastal light station on the headland, with lantern, gallery and keeper's house.
x,y=954*scale,-112*scale;h=ground(x,y)
frustum('16_LightStation',(x,y,h-.8),12,11.2,2.6,'Concrete',12)
for j in range(5):
 frustum('16_LightStation',(x,y,h+1.8+j*5),6.2-j*.57,6.2-(j+1)*.57,5,'White' if j%2==0 else 'Signal',12)
frustum('16_LightStation',(x,y,h+26.8),5.5,5.5,.85,'Deep',12)
frustum('16_LightStation',(x,y,h+27.65),3.6,3.6,4.4,'Light',12)
for j in range(8):
 a=j*pi/4;cube('16_LightStation',(x+3.55*cos(a),y+3.55*sin(a),h+30),(.22,.22,4.65),'Deep')
frustum('16_LightStation',(x,y,h+32),5,.15,3.5,'Signal',12)
cube('16_LightStation',(x-15,y+8,h+2.3),(14,9,5.5),'White');cube('16_LightStation',(x-15,y+8,h+5.35),(15.4,10.4,.8),'Roof')
# Wind farm and marshal shelters give each sector a distinct silhouette.
for xx,yy in [(-380,580),(-491,562),(-610,573)]:
 x,y=xx*scale,yy*scale;h=ground(x,y);H=54
 frustum('17_RidgeTurbines',(x,y,h-.3),2.1,1,H,'White',9)
 cube('17_RidgeTurbines',(x,y,h+H),(3,5,2.7),'White')
 for k in range(3):
  a=k*2*pi/3+.18;u=np.array([sin(a),0,cos(a)]);side=np.array([cos(a),0,-sin(a)]);o=np.array([x,y-2.8,h+H])
  pts=[o+u*2-side*.55,o+u*6-side*1.32,o+u*22,o+u*6+side*.82]
  batch('17_RidgeTurbines').add(pts,[(0,1,2,3),(3,2,1,0)],'White')
for i in range(180,N,267):
 p=at(i,14,0);x,y=p[:2];h=ground(x,y)
 cube('18_MarshalHuts',(x,y,h+1.4),(4.4,3.8,2.8),'White')
 cube('18_MarshalHuts',(x,y,h+2.45),(4.46,3.86,.7),'Window');cube('18_MarshalHuts',(x,y,h+3.12),(5,4.4,.32),'Signal')
def car(x,y,h,m):
 n='19_PaddockCars'
 cube(n,(x,y,h+.53),(4.35,1.9,.65),m);cube(n,(x+.01,y,h+1.00),(2.05,1.62,.63),'Window');cube(n,(x-.12,y,h+1.33),(1.55,1.52,.12),m)
 for dx in [-1.39,1.36]:
  for dy in [-.92,.92]:cube(n,(x+dx,y+dy,h+.36),(.76,.24,.66),'Black')
 cube(n,(x-1.89,y,h+.91),(.43,2.05,.12),'Deep')
for j,m in enumerate(['Signal','Blue','White','Signal']):car((-385+j*22)*scale,-585*scale-15.1,20,m)
add_landmarks(S, at, cube, frustum, batch, ground, scale)
for name,b in buckets.items():
 group='01 • Racing surface' if int(name[:2])<7 else ('02 • Island' if int(name[:2])<12 else '03 • Circuit buildings')
 ob=b.finish(name,group)
 if name=='01_DriveSurface':
  ob['surface']='asphalt';ob['collision']='Driveable concave triangle mesh';ob['width_m']=13.6
  uv=ob.data.uv_layers.new(name='AsphaltMeters')
  for poly in ob.data.polygons:
   i=poly.index//2
   for li in poly.loop_indices:
    vi=ob.data.loops[li].vertex_index;step=i if vi//2==i else i+1
    uv.data[li].uv=(vi%2,step/4)

 if name=='05_Armco':ob['collision']='barrier'
def empty(n,i):
 o=bpy.data.objects.new(n,None);coll('04 • Gameplay').objects.link(o);o.location=at(i,0,.12);o.rotation_euler.z=math.atan2(T[i,1],T[i,0])-pi/2;o.empty_display_type='ARROWS';o.empty_display_size=2;o['forward_axis']='+Y (Blender local)';o['route_index']=i
empty('Spawn_Player',N-4)
for j in range(22):
 distance=data['length']*(.012+j/22)
 arc=np.r_[0,np.cumsum(np.linalg.norm(np.roll(S[:,:3],-1,axis=0)-S[:,:3],axis=1))]
 i=int(np.searchsorted(arc,distance)-1);empty('Supply_%02d'%(j+1),i)
for j,p in enumerate(sectors):empty('Gate_%02d'%(j+1),round(p*N))
sc.world=bpy.data.worlds.new('Coastal daylight');sc.world.use_nodes=True;sc.world.node_tree.nodes['Background'].inputs[0].default_value=(.72,.83,.88,1);sc.world.node_tree.nodes['Background'].inputs[1].default_value=.65
bpy.ops.object.light_add(type='SUN',location=(1500,-2000,2500));sun=bpy.context.object;sun.name='Sun • Afternoon';sun.rotation_euler=(math.radians(35),math.radians(-28),math.radians(-30));sun.data.energy=3;sun.data.angle=.15
def cam(n,loc,target,lens,ortho=None):
 c=bpy.data.cameras.new(n);o=bpy.data.objects.new(n,c);coll('05 • Cameras').objects.link(o);o.location=loc;o.rotation_euler=(Vector(target)-o.location).to_track_quat('-Z','Y').to_euler();c.lens=lens;c.clip_end=22000;c.clip_start=.15
 if ortho:c.type='ORTHO';c.ortho_scale=ortho
 return o
overview=cam('Camera • Island overview',(890,-2540,2750),(0,22,20),40,3280)
idx=N-22;pa=Vector(at(idx,-1.4,1.38));aim=Vector(at((idx+12)%N,-1,1.55));driver=cam('Camera • Starting grid',pa,aim,23)
sc.camera=overview;sc.render.engine='CYCLES';sc.cycles.samples=12;sc.cycles.use_denoising=True;sc.render.resolution_x=1500;sc.render.resolution_y=1000;sc.render.resolution_percentage=100
sc.view_settings.view_transform='AgX';sc.render.image_settings.file_format='PNG'
for area in bpy.context.screen.areas:
 if area.type=='VIEW_3D':
  area.spaces.active.region_3d.view_distance=2200;area.spaces.active.region_3d.view_perspective='CAMERA';area.spaces.active.clip_end=25000;area.spaces.active.overlay.show_overlays=False;area.spaces.active.shading.color_type='MATERIAL'
sc['circuit_length_m']=data['length'];sc['lap_target']='Approximately 5 minutes';sc['driving_direction']='local +Y at Spawn_Player'
bpy.ops.object.select_all(action='DESELECT')
bpy.ops.wm.save_as_mainfile(filepath=str(OUT/'Tidecape_Alpine.blend'),compress=True)
bpy.ops.export_scene.gltf(filepath=str(MODEL),export_format='GLB',export_extras=True,export_yup=True,export_cameras=False,export_lights=False)
sc.render.filepath=str(D/'island.png');bpy.ops.render.render(write_still=True)
sc.camera=driver;sc.render.resolution_x=1360;sc.render.resolution_y=690;sc.cycles.samples=8;sc.render.filepath=str(D/'driver.png');bpy.ops.render.render(write_still=True)

for label,i,dist,lift in [('viaduct',218,18,4),('gallery',1008,18,4),('summit',803,22,9)]:
 camera=cam(label,at(i,-2,lift),at(i+dist,0,3),25)
 sc.camera=camera;sc.render.filepath=str(D/(label+'.png'));bpy.ops.render.render(write_still=True)
