// One connection per browser origin. Never share credentials or research data between tabs.
const tabs = new Set<MessagePort>()
let stream: EventSource | undefined

function broadcast(event: 'update' | 'check' | 'closed') {
  for (const tab of tabs) tab.postMessage(event)
}

function start() {
  stream = new EventSource('/v1/web/events')
  stream.onmessage = () => broadcast('update')
  const stop = (event: 'check' | 'closed') => {
    stream?.close()
    stream = undefined
    broadcast(event)
  }
  stream.addEventListener('revoked', () => stop('check'))
  stream.onerror = () => {
    if (stream?.readyState === EventSource.CLOSED) stop('closed')
  }
}

self.addEventListener('connect', (event) => {
  const tab = (event as MessageEvent).ports[0]
  tabs.add(tab)
  tab.onmessage = () => {
    tabs.delete(tab)
    tab.close()
    if (!tabs.size) {
      stream?.close()
      stream = undefined
    }
  }
  if (!stream) start()
})
