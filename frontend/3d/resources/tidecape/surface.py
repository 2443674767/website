import os
from PIL import Image
import numpy as np
from scipy.ndimage import gaussian_filter, gaussian_filter1d
from scipy.signal import find_peaks
from pathlib import Path
D=Path(os.environ["TIDECAPE_WORK"]);rng=np.random.default_rng(3041);n=512;y,x=np.indices((n,n));fine=rng.normal(0,3,(n,n));grain=gaussian_filter(rng.normal(0,6,(n,n)),1.3,mode='wrap');noise=gaussian_filter(rng.normal(0,1,(n,n)),15,mode='wrap');noise*=1.4/noise.std()
bands=np.zeros_like(x,dtype=float)
for cx,w,strength in [(126,10,4),(195,12,5),(316,12,5),(383,10,4),(139,3,2),(207,3,2),(329,3,2),(395,3,2)]:
 bands+=strength*np.exp(-((x-cx-2*np.cos(2*np.pi*y/n))/w)**2)
tone=grain+noise+fine-bands
im=np.clip(np.array([71,76,77])[None,None,:]+tone[:,:,None],0,255).astype('uint8');Image.fromarray(im).save(D/'asphalt.jpg',quality=90)
s=np.load(D/'route.npy');cur=gaussian_filter1d(abs(s[:,8]),3,mode='wrap'); peaks,_=find_peaks(cur,distance=33,prominence=.004)
top=sorted(sorted(peaks,key=lambda i:-cur[i])[:16]);np.save(D/'peaks.npy',np.array(top))
print('apexes',top)
