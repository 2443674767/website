"""Route-following civil structures. Geometry is shared by Blender and the game."""
import numpy as np
from math import sin, cos, pi, atan2

def add_landmarks(samples, at, cube, frustum, batch, ground, scale):
    def beam(name, start, end, radius, material):
        a,b=np.array(start),np.array(end)
        axis=b-a
        axis/=np.linalg.norm(axis)
        reference=[0,0,1] if abs(axis[2])<.9 else [1,0,0]
        side=np.cross(axis,reference);side*=radius/np.linalg.norm(side)
        up=np.cross(axis,side)
        points=[p+s*side+u*up for p in (a,b) for s,u in [(-1,-1),(1,-1),(1,1),(-1,1)]]
        batch(name).add(points,[(3,2,1,0),(4,5,6,7),(0,1,5,4),(1,2,6,5),(2,3,7,6),(3,0,4,7)],material)
    # Two steel through-arches carry the road over the flooded cut.
    name='20_TidalViaduct'
    for start in [229,250]:
        for side in [-9.7,9.7]:
            last=None
            for step in range(22):
                i=start+step
                foot=at(i,side,-1.45);top=at(i,side,2+20*sin(pi*step/21))
                if last:
                    beam(name,last,top,.48,'Steel');beam(name,at(i-1,side,-1.45),foot,.68,'Tunnel')
                if step%3==0:
                    beam(name,foot,top,.17,'Steel')
                    beam(name,at(i,-9.7,-1.48),at(i,9.7,-1.48),.40,'Tunnel')
                    if 4<step<17:beam(name,at(i,-side,2+20*sin(pi*step/21)),top,.20,'Steel')
                last=top
    for i in [229,250,271]:
        for w in [-8,8]:
            x,y,z=at(i,w,-1)
            frustum(name,(x,y,-3),2.4,1.85,z+3,'Concrete',10)
    # Ribbed gallery follows bank and altitude; side openings frame mountain views.
    name='21_AlpineGallery'
    def arch(i):
        return [at(i,w,h) for w,h in [(-10.7,0),(-10.7,5.4),(-7.1,8.8),(0,9.7),(7.1,8.8),(10.7,5.4),(10.7,0)]]
    for i in range(1016,1065,2):
        ring,end=arch(i),arch(i+2)
        for j in range(1,5):
            batch(name).add([ring[j],ring[j+1],end[j+1],end[j]],[(0,1,2,3)],'Tunnel')
        if (i-1016)%6==0:
            for a,b in zip(ring,ring[1:]):beam(name,a,b,.36,'Concrete')
            for side in [-8,8]:beam(name,at(i,side,7.25),at(i+1,side,7.25),.15,'Lamp')
        beam(name,ring[1],end[1],.29,'Concrete')
        beam(name,ring[5],end[5],.29,'Concrete')
    # Weathered sea stacks and snow peaks make the horizon readable at driver height.
    for j,(x,y,h,r) in enumerate([(1490,-515,149,68),(1455,-541,83,44),(1508,-574,107,48),(1560,-478,69,42),(-1190,597,109,56)]):
        for k in range(4):
            f=k/4
            frustum('22_BasaltStacks',(x*scale+2*k,y*scale,-3+h*f),r*(1-.57*f),r*(.85-.57*f),h/4,'Ridge' if k%2==0 else 'Granite1',7,j,1,.67)
    for j in range(11):
        x=(-2050+j*380)*scale;y=(2020+210*sin(j*1.78))*scale
        h=240+220*(.5+.5*sin(j*2.7));r=360+55*cos(j)
        frustum('23_FarAlps',(x,y,-6),r,r*.36,h*.71,'Ridge',8,j,1.45,.84)
        frustum('23_FarAlps',(x,y,-6+h*.71),r*.36,3,h*.29,'Snow',8,j,1.45,.84)
    # Find the steepest approach-facing rock face in the descent. A narrow
    # cascade follows the actual terrain all the way down to the roadside basin.
    best=None
    for i in range(1115,1370,6):
        for side in [-1,1]:
            heights=[ground(*at(i,side*w,0)[:2]) for w in range(19,100,8)]
            drop=heights[-1]-heights[0]
            if best is None or drop>best[0]:best=drop,i,side
    _,i,side=best
    p=samples[i,:2];normal=samples[i,5:7];tangent=samples[i,3:5]
    for stripe,centre,width,material in [(0,0,2.5,'Sea'),(1,-.6,.32,'Foam'),(2,1.3,.19,'Foam')]:
        previous=None
        for step in range(81):
            lateral=19+step
            middle=p+side*normal*lateral+tangent*(centre+.9*sin(step*.069))
            pair=[]
            for edge in [-1,1]:
                xy=middle+tangent*edge*width
                pair.append((*xy,ground(*xy)+.45+stripe*.09))
            if previous:batch('24_RockfaceCascade').add(previous+pair[::-1],[(0,1,2,3)],material)
            previous=pair
    # Harbour on the southern coast: a timber jetty, sailing dinghies and floats.
    cx,cy=8*scale,-706*scale
    cube('25_Harbour',(cx,cy,1),(7,78,1),'Timber')
    for j in range(6):
        for side in [-2.7,2.7]:frustum('25_Harbour',(cx+side,cy-32+j*12,-2),.43,.40,4,'Timber',7)
    for j in range(7):
        x=cx+(-1 if j%2 else 1)*(12+9*(j%3));y=cy-29-j*6
        frustum('25_Harbour',(x,y,-1.35),1.15,.96,1.25,'Deep',7,j,1.12,3.25)
        frustum('25_Harbour',(x,y,-.32),.16,.075,8.8,'Timber',7)
        batch('25_Harbour').add([(x+.19,y+.1,.66),(x+.19,y+.1,7.9),(x+.19,y-3.4,1.1)],[(0,1,2)],'Signal' if j%3==0 else 'White')
