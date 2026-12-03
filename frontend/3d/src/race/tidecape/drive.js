export class CircuitDrive {
  constructor(data) {
    this.p=data.samples; this.n=this.p.length; this.length=data.length;
    this.gates=[0,.137,.305,.456,.64,.828].map(s=>Math.round(this.n*s));
    this.dist=[0]; this.geom=this.p.map((a,i)=>{
      let b=this.p[(i+1)%this.n], dx=b[0]-a[0],dy=b[1]-a[1],dz=b[2]-a[2],l=Math.hypot(dx,dy);
      this.dist.push(this.dist[i]+Math.hypot(l,dz));return [dx/l,dy/l,l,dz/l];
    });
    this.restart();
  }
  restart() {
    this.elapsed=0; this.lap=0;this.last=0;this.best=0;this.next=0;this.message='';this.place(this.n-4);
  }
  place(i) { const a=this.p[i],g=this.geom[i];this.x=a[0];this.y=a[1];this.yaw=Math.atan2(g[1],g[0]);this.speed=0;this.steer=0;this.i=i;this.u=0;this.off=0;this.height=a[2];this.bank=a[3];this.pitch=g[3]; }
  step(dt, gas, brake, turn) {
    const old=this.i;
    if(this.lap)this.elapsed+=dt;
    const v=this.speed, speed=Math.abs(v);
    const targetSteer=turn*(.54/(1+speed*.035));
    this.steer+=(targetSteer-this.steer)*(1-Math.exp(-dt*(turn?5.4:8)));
    const resist=.19+.00072*v*v+(Math.abs(this.off)>6.48?2.7:0);
    let drive=gas?(v>=-.1?7.6/(1+speed*.021):12):0;
    if(brake)drive-=v>.25?13:2.9;
    let a=drive-Math.sign(v)*resist-9.81*this.pitch*Math.cos(this.yaw-Math.atan2(this.geom[old][1],this.geom[old][0]));
    this.speed=Math.max(-8,Math.min(62,v+a*dt));
    if(!gas&&!brake&&speed<.19)this.speed=0;
    if(Math.abs(this.off)>6.8&&speed>22)this.speed*=Math.exp(-dt*.7);
    const yawRate=this.speed*Math.tan(this.steer)/2.73;
    const grip=Math.max(.23,12.2/Math.max(6,Math.abs(this.speed)));
    this.yaw+=Math.max(-grip,Math.min(grip,yawRate))*dt;
    this.x+=this.speed*Math.cos(this.yaw)*dt;this.y+=this.speed*Math.sin(this.yaw)*dt;
    let min=Infinity, bi=old,bu=0,bo=0;
    for(let k=-5;k<=5;k++){
      const i=(old+k+this.n)%this.n,p=this.p[i],g=this.geom[i],x=this.x-p[0],y=this.y-p[1];
      const u=Math.max(0,Math.min(1,(x*g[0]+y*g[1])/g[2]));
      const d=(x-u*g[2]*g[0])**2+(y-u*g[2]*g[1])**2;
      if(d<min){min=d;bi=i;bu=u;bo=-x*g[1]+y*g[0];}
    }
    const p=this.p[bi],q=this.p[(bi+1)%this.n],g=this.geom[bi];
    if(Math.abs(bo)>8.12){
      let side=Math.sign(bo);bo=side*8.12;
      this.x=p[0]+bu*(q[0]-p[0])-g[1]*bo;this.y=p[1]+bu*(q[1]-p[1])+g[0]*bo;
      const roadAngle=Math.atan2(g[1],g[0]),error=Math.atan2(Math.sin(this.yaw-roadAngle),Math.cos(this.yaw-roadAngle));
      if(Math.sin(error)*this.speed*side>0){
        this.speed*=Math.exp(-dt*(1.05+2*Math.abs(Math.sin(error))));
        const align=Math.cos(error)>=0?0:Math.sign(error)*Math.PI;
        this.yaw+=(align-error)*(1-Math.exp(-5*dt));
      }
    }
    this.i=bi;this.u=bu;this.off=bo;this.bank=p[3]+bu*(q[3]-p[3]);
    this.height=p[2]+bu*(q[2]-p[2])+this.bank*bo;this.pitch=g[3];
    this.message='';
    const advance=(bi-old+this.n)%this.n, target=this.gates[this.next], gap=(target-old+this.n)%this.n;
    if(advance>0&&advance<6&&gap>0&&gap<=advance){
      if(this.next===0){if(this.lap){this.last=this.elapsed;this.best=this.best?Math.min(this.best,this.last):this.last;}
        this.lap++;this.elapsed=0;this.message='line';
      }else this.message='sector';
      this.next=(this.next+1)%this.gates.length;
    }
  }
}
