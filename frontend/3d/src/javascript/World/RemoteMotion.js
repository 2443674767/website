import { Quaternion, Vector3 } from 'three'

// Each driver sends and observes at 8 Hz. Reserve both polling intervals
// plus 50 ms for jitter, even if an observer polls just before each update.
export const playbackDelay = 300
const recoveryDuration = 200

// The mask refers to the exact last wire pose, before quaternion normalization
// or interpolation. Changed fields follow in x/y/z, quaternion, steering, epoch order.
export function applyPoseDelta(player, delta, serverTime)
{
    const mask = delta[2]
    let index = 3
    for(let axis = 0; axis < 7; axis++)
    {
        if(mask & (1 << axis)) player.pose[axis] = delta[index++]
    }
    if(mask & 128) player.steering = delta[index++]
    if(mask & 256) player.motionEpoch = delta[index]
    player.updatedAt = serverTime - delta[1]
}

export default class RemoteMotion
{
    constructor()
    {
        this.samples = []
    }

    get latest()
    {
        return this.samples.at(-1)
    }

    push(player, fallbackTime = player.updatedAt, playbackAtArrival = fallbackTime - playbackDelay)
    {
        const at = player.updatedAt ?? fallbackTime
        const epoch = player.motionEpoch ?? 0
        const previous = this.latest
        if(previous && (at < previous.at || (at === previous.at && epoch === previous.epoch))) return false

        const sample = {
            at, epoch,
            position: new Vector3().fromArray(player.pose),
            heading: new Quaternion().fromArray(player.pose, 3).normalize(),
            steering: player.steering ?? 0
        }
        // Older servers don't flag teleports. Keep that heuristic confined to
        // legacy frames so fast driving never snaps on the current protocol.
        const cut = !previous || epoch !== previous.epoch ||
            (player.motionEpoch == null && previous.position.distanceToSquared(sample.position) > 100)
        if(cut)
        {
            this.samples.length = 0
            this.recovery = null
        }
        else if(this.displayed && (at - previous.at > 750 || playbackAtArrival > previous.at + 30))
        {
            // Playback ran out of samples. Start the blend at packet receipt
            // from exactly the pose that is still on screen.
            this.recovery = {
                start: playbackAtArrival,
                position: this.displayed.position.clone(),
                heading: this.displayed.quaternion.clone(),
                steering: this.steering
            }
            this.samples.length = 0
        }
        this.samples.push(sample)
        if(this.samples.length > 12) this.samples.shift()
        return cut
    }

    sample(time, target)
    {
        while(this.samples.length > 1 && this.samples[1].at <= time) this.samples.shift()
        const [from, to] = this.samples
        if(!to || time <= from.at)
        {
            target.position.copy(from.position)
            target.quaternion.copy(from.heading)
            this.steering = from.steering
        }
        else
        {
            const t = (time - from.at) / (to.at - from.at)
            target.position.lerpVectors(from.position, to.position, t)
            target.quaternion.slerpQuaternions(from.heading, to.heading, t)
            this.steering = from.steering + (to.steering - from.steering) * t
        }
        if(this.recovery)
        {
            const remaining = 1 - Math.max(0, time - this.recovery.start) / recoveryDuration
            if(remaining <= 0) this.recovery = null
            else
            {
                target.position.lerp(this.recovery.position, remaining)
                target.quaternion.slerp(this.recovery.heading, remaining)
                this.steering += (this.recovery.steering - this.steering) * remaining
            }
        }
        this.displayed = target
        return this.steering
    }
}
