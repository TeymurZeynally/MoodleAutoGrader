import { useCallback, useEffect, useState } from 'react'
import { App, Badge, Button, Popconfirm, Space, Tooltip, Typography } from 'antd'
import { RobotOutlined, StopOutlined } from '@ant-design/icons'
import { AIStatus, api, duration, errText } from '../api'
import { useNow, usePoll } from '../App'

// useAIStatus polls what the model is doing; every page that shows AI progress shares the same answer.
export function useAIStatus(ms = 4000) {
  const [st, setSt] = useState<AIStatus | null>(null)
  const load = useCallback(() => { api.aiStatus().then(setSt, () => {}) }, [])
  useEffect(load, [load])
  usePoll(load, true, ms)

  return st
}

// AIStatusBadge is the header indicator: the job on the model server right now, its step and the queue.
export function AIStatusBadge() {
  const st = useAIStatus()
  const now = useNow(!!st?.activity)

  if (!st?.enabled) return null
  const a = st.activity
  if (!a) {
    return <Space size={4}><Typography.Text type="secondary"><RobotOutlined /> AI idle{st.queued ? ` · ${st.queued} in queue` : ''}</Typography.Text>{st.queued > 0 && <StopAll />}</Space>
  }

  const silent = now - new Date(a.updated_at).getTime()
  const what = a.kind === 'checklist' ? 'building the checklist' : `${a.student ?? 'a work'} · ${a.step}`
  const text = `AI: ${what} · ${duration(now - new Date(a.started_at).getTime())}${st.queued ? ` · ${st.queued} in queue` : ''}`
  return (
    <Space size={4}>
      <Tooltip title={<>{a.assignment}<br />{a.kind === 'work' ? `Step: ${a.step}` : 'The checklist is built from the assignment description'}{silent > 600_000 ? <><br />No update for {duration(silent)}: the job may have stopped</> : null}</>}>
        <a href={a.assignment_id ? `#/assignment/${a.assignment_id}` : '#/courses'} style={{ color: 'rgba(0,0,0,.88)', maxWidth: 560, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
          <Badge status={silent > 600_000 ? 'warning' : 'processing'} /> <RobotOutlined /> {text}
        </a>
      </Tooltip>
      <StopAll />
    </Space>
  )
}

// StopAll stops the AI check in every course the teacher grades, as Stop on the page of each assignment does.
function StopAll() {
  const { message } = App.useApp()
  const [busy, setBusy] = useState(false)

  const stop = async () => {
    setBusy(true)
    try {
      const { stopped } = await api.stopAllAssess()
      message.success(stopped ? `Stopped the AI check of ${stopped} assignment(s)` : 'The AI check is busy with no course of yours')
    } catch (e) { message.error(errText(e)) } finally { setBusy(false) }
  }

  return (
    <Popconfirm title="Stop the AI check?" description="In every course you grade: the works waiting leave the queue. Finished results stay." okText="Stop" okButtonProps={{ danger: true }} onConfirm={stop}>
      <Tooltip title="Stop the AI check and clear the queue"><Button size="small" type="text" danger icon={<StopOutlined />} loading={busy} /></Tooltip>
    </Popconfirm>
  )
}
