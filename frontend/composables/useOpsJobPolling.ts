// Poll only while visible, scheduling the next tick after the previous refresh.
export function useOpsJobPolling(refresh:()=>Promise<unknown>, busy:()=>boolean) {
  let timer:ReturnType<typeof setTimeout>|undefined
  let stopped=false,executing=false
  const schedule=()=>{if(!stopped)timer=setTimeout(tick,20000)}
  const tick=async()=>{
    if(stopped)return
    if(executing||document.hidden||busy()){schedule();return}
    executing=true
    try{await refresh()}catch{/* The page's async data exposes request errors. */}
    finally{executing=false;schedule()}
  }
  const visibility=()=>{if(timer)clearTimeout(timer);if(document.hidden)return;if(executing)return;void tick()}
  onMounted(()=>{schedule();document.addEventListener('visibilitychange',visibility)})
  onScopeDispose(()=>{stopped=true;if(timer)clearTimeout(timer);if(import.meta.client)document.removeEventListener('visibilitychange',visibility)})
}
