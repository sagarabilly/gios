/** Whether the first motion pushed outward, by place on the lower half of the ball (east, north, both within 1). */
export function compression(strike: number, dip: number, rake: number): (east: number, north: number) => boolean {
  const [f, d, l] = [strike, dip, rake].map((x) => (x * Math.PI) / 180)
  const { sin, cos } = Math
  const slip = [cos(l) * cos(f) + sin(l) * cos(d) * sin(f), cos(l) * sin(f) - sin(l) * cos(d) * cos(f), -sin(l) * sin(d)]
  const normal = [-sin(d) * sin(f), sin(d) * cos(f), -cos(d)]
  return (east, north) => {
    const i = 2 * Math.asin(Math.min(1, Math.hypot(east, north) / Math.SQRT2)), az = Math.atan2(east, north)
    const ray = [sin(i) * cos(az), sin(i) * sin(az), cos(i)]
    const dot = (a: number[]) => a[0] * ray[0] + a[1] * ray[1] + a[2] * ray[2]
    return dot(slip) * dot(normal) > 0
  }
}
