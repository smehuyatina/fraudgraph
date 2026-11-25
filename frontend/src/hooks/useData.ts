import { useEffect, useState } from 'react'
import { api, socketProtocols } from '../services/api'
import type { Network } from '../types'

export function useData<T>(path: string | null, version: number | string) {
  const [record, setRecord] = useState<{ path: string; data?: T; error?: Error }>()
  useEffect(() => {
    if (!path) return
    const controller = new AbortController()
    api<T>(path, { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setRecord({ path, data }) })
      .catch(error => { if (!controller.signal.aborted) setRecord(previous => ({ path, data: previous?.path === path ? previous.data : undefined, error })) })
    return () => controller.abort()
  }, [path, version])
  return path && record?.path === path ? record : { data: undefined, error: undefined }
}

export function useStream(authVersion: number) {
  const [live, setLive] = useState(false)
  const [revision, setRevision] = useState(0)
  const [heartbeat, setHeartbeat] = useState(0)
  const [network, setNetwork] = useState<Network>()
  useEffect(() => {
    let stop = false
    let timer: ReturnType<typeof setTimeout>
    let socket: WebSocket
    function connect() {
      socket = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/v1/stream', socketProtocols())
      socket.onopen = () => { if (!stop) setLive(true) }
      socket.onmessage = event => {
        if (stop) return
        try {
          const message = JSON.parse(event.data)
          if (message.type === 'snapshot') {
            setRevision(message.revision)
            setNetwork(message.network)
            setHeartbeat(value => value + 1)
          }
        } catch { /* Ignore invalid messages and reconnect on close. */ }
      }
      socket.onclose = () => {
        if (stop) return
        setLive(false)
        timer = setTimeout(connect, 2200)
      }
      socket.onerror = () => socket.close()
    }
    connect()
    return () => {
      stop = true
      clearTimeout(timer)
      socket?.close()
    }
  }, [authVersion])
  return { live, revision, network, heartbeat }
}
