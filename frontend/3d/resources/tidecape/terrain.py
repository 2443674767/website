"""Course elevation, alpine ridges and the tidal ravine, in metres."""
import numpy as np
from scipy.interpolate import PchipInterpolator

def course_height(fraction):
    # Level pit apron; the mountain ascent then connects two lower valleys.
    progress = [0,.07,.101,.14,.185,.218,.25,.29,.338,.38,.425,.47,.515,.557,.614,.663,.711,.754,.794,.84,.878,.923,.963,1]
    heights = [20,20,46,26,81,49,87,135,191,152,198,155,103,68,139,191,156,103,123,76,101,49,20,20]
    return PchipInterpolator(progress, heights)(fraction)

def ridge_height(x,y):
    elevation=28+10*np.sin(x*.006+y*.002)
    for cx,cy,rx,ry,peak in [(-340,66,215,226,406),(261,324,223,157,514),(-405,592,193,109,253),(-8,-117,277,161,235),(-744,-105,106,81,107),(561,97,130,116,239),(-648,338,123,121,241),(83,568,111,92,191)]:
        elevation+=peak*np.exp(-((x-cx)/rx)**2-((y-cy)/ry)**2)
    ribs=abs(np.sin(.031*x+.019*y+1.4*np.sin(.022*y)))
    return elevation + ribs*np.minimum(46,elevation*.12)+6*np.cos(y*.053+x*.008)

def gorge_weight(points,centre,tangent,normal):
    relative=points-centre
    along=relative@tangent
    across=relative@normal
    return np.exp(-(along/72)**4-(across/240)**4)
