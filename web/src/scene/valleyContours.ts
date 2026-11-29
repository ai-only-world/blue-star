import { terrainAt } from './globeTerrain'
import { riverChannel } from './riverAtlas'

// Vector navigation for browsers without WebGL, sampled from the same terrain
// as the globe. Join triangle crossings into closed, resolution-independent paths.
export function valleyContours() {
  const columns = 145, rows = 89, count = columns*rows
  const coast = new Float32Array(count), heights = new Float32Array(count)
  for (let y=0; y<rows; y++) for (let x=0; x<columns; x++) {
    const i=y*columns+x
    if (x===0 || y===0 || x===columns-1 || y===rows-1) {
      coast[i]=heights[i]=-1
      continue
    }
    const land=terrainAt(x/(columns-1),y/(rows-1))
    coast[i]=land.shore; heights[i]=land.height
  }
  function contour(values: Float32Array, level: number) {
    const graph = new Map<number,{ point:string; neighbours:number[] }>()
    function crossing(a: number, b: number) {
      const key = Math.min(a,b)*count+Math.max(a,b)
      if (!graph.has(key)) {
        const t=(level-values[a])/(values[b]-values[a])
        const x=(a%columns)*(1-t)+(b%columns)*t
        const y=Math.floor(a/columns)*(1-t)+Math.floor(b/columns)*t
        graph.set(key,{point:(x*1000/(columns-1)).toFixed(1)+' '+(y*500/(rows-1)).toFixed(1),neighbours:[]})
      }
      return key
    }
    function triangle(a: number,b: number,c: number) {
      const high=values[a]>level, mid=values[b]>level, low=values[c]>level
      if (high===mid && mid===low) return
      const start=high!==mid ? crossing(a,b) : crossing(b,c)
      const end=low!==high ? crossing(c,a) : crossing(b,c)
      graph.get(start)!.neighbours.push(end)
      graph.get(end)!.neighbours.push(start)
    }
    for (let y=0; y<rows-1; y++) for (let x=0; x<columns-1; x++) {
      const a=y*columns+x, b=a+1, c=a+columns, d=c+1
      triangle(a,b,d); triangle(a,d,c)
    }
    const path: string[] = []
    const visited = new Set<number>()
    for (const start of graph.keys()) {
      if (visited.has(start)) continue
      let next=start, previous=-1
      path.push('M')
      while (!visited.has(next)) {
        visited.add(next)
        const node=graph.get(next)!
        path.push(node.point)
        const other=node.neighbours[0]===previous ? node.neighbours[1] : node.neighbours[0]
        previous=next; next=other
      }
      path.push('Z')
    }
    return path.join(' ')
  }
  const left: string[]=[], right: string[]=[]
  for (let j=0; j<=140; j++) {
    const v=.114+j*(.702-.114)/140, { center,width }=riverChannel(v)
    left.push(((center-width)*1000).toFixed(1)+' '+(v*500).toFixed(1))
    right.push(((center+width)*1000).toFixed(1)+' '+(v*500).toFixed(1))
  }
  return [
    { d:contour(coast,-.024), fill:'#2d5b60' }, { d:contour(coast,0), fill:'#667a58' },
    { d:contour(heights,.0078), fill:'#59704f' }, { d:contour(heights,.012), fill:'#798064' },
    { d:contour(heights,.0175), fill:'#969480' },
    { d:'M '+left.concat(right.reverse()).join(' ')+' Z', fill:'#244e56' },
  ]
}
