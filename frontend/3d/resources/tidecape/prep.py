import numpy as np, math, json, os
from scipy.interpolate import CubicHermiteSpline, CubicSpline
from scipy.spatial import cKDTree, Delaunay
from PIL import Image, ImageDraw, ImageFont
from pathlib import Path
from terrain import course_height, ridge_height, gorge_weight
D=Path(os.environ['TIDECAPE_WORK']); D.mkdir(exist_ok=True,parents=True)
# XY drafting coordinates in the island plan. Start on the south shore, travel east.
P=np.array([[-510,-585],[60,-585],[484,-585],[650,-552],[720,-455],[687,-355],[760,-289],[864,-238],[904,-134],[861,-80],[762,-76],[717,-19],[777,65],[870,133],[861,213],[780,252],[623,253],[527,320],[581,411],[733,436],[799,513],[764,586],[633,613],[421,566],[257,595],[111,685],[-29,706],[-132,653],[-140,555],[-50,451],[50,374],[43,301],[-39,275],[-158,329],[-257,425],[-336,450],[-426,404],[-547,444],[-712,511],[-832,458],[-870,350],[-828,256],[-700,195],[-547,165],[-510,95],[-557,32],[-725,35],[-862,8],[-916,-88],[-887,-218],[-758,-283],[-619,-220],[-492,-198],[-410,-269],[-452,-359],[-631,-369],[-736,-439],[-710,-530],[-621,-575]],float)
N=len(P); ds=np.linalg.norm(np.roll(P,-1,axis=0)-P,axis=1); knots=np.r_[0,np.cumsum(ds)]
q=(np.roll(P,-1,axis=0)-P)/ds[:,None]
t=q+np.roll(q,1,axis=0); t/=np.linalg.norm(t,axis=1)[:,None]
spline=CubicHermiteSpline(knots,np.vstack([P,P[0]]),np.vstack([t,t[0]]),axis=0)
u=np.linspace(0,knots[-1],40001)
raw=spline(u); dist=np.r_[0,np.cumsum(np.linalg.norm(np.diff(raw,axis=0),axis=1))]
scale=9993/dist[-1]; u0=np.interp(np.arange(2500)/2500*dist[-1],dist,u)
xy=spline(u0)*scale
# Elevations are interpolated periodically along distance with a level pit straight.
f=np.arange(2500)/2500
z=course_height(f)
T=np.roll(xy,-1,axis=0)-np.roll(xy,1,axis=0);T/=np.linalg.norm(T,axis=1)[:,None]; L=np.column_stack([-T[:,1],T[:,0]])
seg=np.linalg.norm(np.roll(xy,-1,axis=0)-xy,axis=1)
a=np.unwrap(np.arctan2(T[:,1],T[:,0]));curv=np.arctan2(T[:,0]*np.roll(T[:,1],-1)-T[:,1]*np.roll(T[:,0],-1),(T*np.roll(T,-1,axis=0)).sum(axis=1))/seg
from scipy.ndimage import gaussian_filter1d
bank=np.clip(-gaussian_filter1d(curv,4,mode='wrap')*2.6,-.084,.084)
length=float(np.linalg.norm(np.diff(np.vstack([np.column_stack([xy,z]),np.r_[xy[0],z[0]]]),axis=0),axis=1).sum())
S=np.column_stack([xy,z,T,L,bank,curv])
np.save(D/'route.npy',S)
data=dict(length=round(length,2),samples=np.column_stack([xy,z,bank]).round(4).tolist(),scale=scale)
(D/'route.json').write_text(json.dumps(data,separators=(',',':')))
print('km',length/1000,'scale',scale,'minradius',1/max(abs(curv)),'grade',max(abs((np.roll(z,-1)-z)/seg)), 'extent',xy.min(axis=0),xy.max(axis=0))
# All terrain faces follow the road edges with a pair of lock-step verge rings.
rng=np.random.default_rng(829)
tree=cKDTree(xy)
coarse=np.arange(0,2500,4); edge=9.2
rim1=xy[coarse]+L[coarse]*edge; rim2=xy[coarse]-L[coarse]*edge
# Coastline anchored around bays and prominent headlands. All shore vertices reach sea level.
coast=np.array([[-1090,-246],[-961,-395],[-835,-685],[-600,-739],[-375,-680],[-90,-659],[130,-703],[341,-701],[552,-663],[775,-619],[819,-452],[902,-345],[1040,-264],[1080,-112],[1005,18],[1036,166],[1024,302],[901,378],[990,537],[932,684],[761,753],[536,713],[371,677],[179,775],[-28,837],[-240,766],[-358,615],[-504,625],[-733,705],[-920,645],[-1042,472],[-1012,290],[-930,155],[-1027,51],[-1108,-87]],float)*scale
def inside(x,y,poly):
    X,Y=poly.T; x1=np.roll(X,1);y1=np.roll(Y,1)
    return np.count_nonzero(((Y>y)!=(y1>y)) & (x < (x1-X)*(y-Y)/(y1-Y+1e-20)+X))%2==1
shore=[]
for i,p in enumerate(coast):
    nex=coast[(i+1)%len(coast)]; e=nex-p; ln=np.linalg.norm(e);normal=np.array([-e[1],e[0]])/ln
    for j in np.arange(0,1,1/math.ceil(ln/26)):
        shore.append(p+e*j+normal*(rng.uniform(-9,9)*np.sin(np.pi*j)))
shore=np.array(shore); coasttree=cKDTree(shore)
grid=[]
for y in np.arange(shore[:,1].min(),shore[:,1].max(),31):
    for x in np.arange(shore[:,0].min(),shore[:,0].max(),31):
        p=np.array([x,y])+rng.uniform(-10,10,2)
        if inside(*p,shore) and tree.query(p)[0]>19 and coasttree.query(p)[0]>12: grid.append(p)
pts=np.vstack([grid,rim1,rim2,shore]); G=len(grid); K=len(rim1)
d,ix=tree.query(pts); cd=coasttree.query(pts)[0]
a=np.clip((d-9)/86,0,1);a=a*a*(3-2*a)
height=(1-a)*(z[ix]-.8)+a*ridge_height(*(pts.T/scale))
shore_w=np.clip(cd/70,0,1);height=(height*shore_w**.72)-1.8*(1-shore_w)
h1=z[coarse]+bank[coarse]*edge-.22;h2=z[coarse]-bank[coarse]*edge-.22
height[G:G+K]=h1;height[G+K:G+K*2]=h2;height[G+K*2:]=-1.8
bridge_index=250
gorge=gorge_weight(pts,xy[bridge_index],T[bridge_index],L[bridge_index])
height=(1-gorge)*height+gorge*(-2.5)
tri=Delaunay(pts).simplices
cent=pts[tri].mean(axis=1)
ok=np.array([inside(*p,shore) for p in cent]);tri=tri[ok];cent=cent[ok]
# Suppress triangles under the asphalt. This leaves a clean physical driving surface.
mid_d,_=tree.query(cent); keep=mid_d>edge-.1;tri=tri[keep];cent=cent[keep]
v=np.column_stack([pts,height]); faceNormals=np.cross(v[tri[:,1]]-v[tri[:,0]],v[tri[:,2]]-v[tri[:,0]])
slope=np.linalg.norm(faceNormals[:,:2],axis=1)/np.maximum(1,abs(faceNormals[:,2]))
ch=height[tri].mean(axis=1);cd=coasttree.query(cent)[0]
tone=np.where(cd<13,3,np.where((slope>.91)|(ch>161),2,np.where((ch>96)|(slope>.57),1,0)))
np.savez(D/'land.npz',verts=v,faces=tri,tone=tone,shore=shore)
# Atlas panels are physically placed alongside the road; packed into the GLB.
fontdir=Path(os.environ.get('TIDECAPE_FONT_DIR','/System/Library/Fonts/Supplemental'))
def font(size,typ='DIN Condensed Bold.ttf'):return ImageFont.truetype(str(fontdir/typ),size)
labels=[('TIDECAPE','GRAND PRIX  /  COASTAL CIRCUIT'),('01','TIDAL VIADUCT'),('02','LIGHTHOUSE ESSES'),('03','ALPINE GALLERY'),('04','FOREST HAIRPINS'),('05','WESTERN SHELF'),('06','HARBOUR RETURN'),('150','BRAKING'),('100','BRAKING'),('50','BRAKING'),('PIT','RACE CONTROL'),('APEX','CIRCUIT EQUIPMENT')]
im=Image.new('RGB',(1024,256*len(labels)), '#122d35');draw=ImageDraw.Draw(im)
for i,(big,sub) in enumerate(labels):
    y=i*256;draw.rectangle((0,y,1024,y+255),fill='#15363d');draw.rectangle((0,y,17,y+255),fill='#ff714a')
    draw.text((47,y+10),big,font=font(160),fill='#f9f3d9',stroke_width=0)
    draw.text((55,y+179),sub,font=font(42,'Arial Bold.ttf'),fill='#b9d6bf')
    for j in range(3):
        x=875+j*32;draw.polygon([(x,y+45),(x+19,y+45),(x-13,y+106),(x-32,y+106)],fill='#fa714a')
im.save(D/'panels.png')
