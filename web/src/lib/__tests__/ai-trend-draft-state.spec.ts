import { afterEach, describe, expect, it, vi } from 'vitest'

import { createAITrendDraftState } from '../ai-trend-draft-state'

function createFrameScheduler() {
  let nextHandle = 0
  const callbacks = new Map<number, FrameRequestCallback>()

  const flushNext = () => {
    const entry = callbacks.entries().next()
    if (entry.done) return false
    const [handle, callback] = entry.value
    callbacks.delete(handle)
    callback(0)
    return true
  }

  return {
    requestFrame: (callback: FrameRequestCallback) => {
      nextHandle += 1
      callbacks.set(nextHandle, callback)
      return nextHandle
    },
    cancelFrame: (handle: number) => callbacks.delete(handle),
    flushNext,
    flushAll: () => {
      while (flushNext()) {
        // Flush the visual queue one animation frame at a time.
      }
    },
  }
}

describe('AI trend draft state', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('consumes the backend NDJSON stream and stores its draft', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          [
            JSON.stringify({
              type: 'operation',
              status: 'running',
              tool: 'classify_service_modes',
            }),
            JSON.stringify({
              type: 'operation',
              status: 'completed',
              tool: 'classify_service_modes',
            }),
            JSON.stringify({
              type: 'operation',
              status: 'running',
              tool: 'analyze_intent',
            }),
            JSON.stringify({
              type: 'operation',
              status: 'completed',
              tool: 'analyze_intent',
            }),
            JSON.stringify({
              type: 'operation',
              status: 'running',
              tool: 'list_available_values',
              params: { dimension: 'technology' },
            }),
            JSON.stringify({
              type: 'operation',
              status: 'completed',
              tool: 'list_available_values',
              params: { dimension: 'technology' },
            }),
            JSON.stringify({
              type: 'operation',
              status: 'running',
              tool: 'explain_draft',
            }),
            JSON.stringify({
              type: 'operation',
              status: 'completed',
              tool: 'explain_draft',
            }),
            JSON.stringify({
              type: 'draft',
              status: 'completed',
              draft: {
                contract_version: 'ai-trend-draft-v1',
                status: 'complete',
                curves: [
                  {
                    condition: {
                      dimension: 'technology',
                      value: 'redis',
                      includeSecondary: false,
                      operator: '',
                    },
                    label: 'Redis',
                    match_status: 'exact',
                    reason: '按当前正式值匹配',
                    selected: true,
                    sub_query_ids: ['technologies'],
                  },
                ],
                explanation: '按当前周期岗位平均数量整理候选，应用前仍可修改。',
              },
            }),
            JSON.stringify({ type: 'done', status: 'success' }),
          ].join('\n') + '\n',
          { headers: { 'Content-Type': 'application/x-ndjson' } },
        ),
      ),
    )
    const state = createAITrendDraftState()

    await state.submit('哪些数据库正在被使用？')

    expect(state.status).toBe('success')
    expect(state.draft?.curves).toHaveLength(1)
    expect(state.draft?.explanation).toContain('岗位平均数量')
    expect(state.operations.map((operation) => operation.tool)).toContain('analyze_intent')
    expect(state.operations.map((operation) => operation.tool)).toContain('classify_service_modes')
    expect(state.operations.map((operation) => operation.tool)).toContain('explain_draft')
    expect(state.operations.map((operation) => operation.tool)).toContain('list_available_values')
  })

  it('defaults an AI job-family draft with no scope to primary-only before applying it', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          new Response(
            [
              JSON.stringify({
                type: 'draft',
                status: 'completed',
                draft: {
                  contract_version: 'ai-trend-draft-v1',
                  status: 'complete',
                  curves: [
                    {
                      condition: { dimension: 'job_family', value: 'backend', operator: '' },
                      label: '后端',
                      match_status: 'exact',
                      reason: '按岗位族匹配',
                      selected: true,
                      sub_query_ids: ['job_families'],
                    },
                  ],
                },
              }),
              JSON.stringify({ type: 'done', status: 'success' }),
            ].join('\n') + '\n',
          ),
      ),
    )
    const state = createAITrendDraftState()

    await state.submit('随便给一条岗位族曲线')

    const applied = [] as boolean[]
    state.applySelected((condition) => applied.push(condition.includeSecondary))
    expect(state.draft?.curves[0]?.condition.includeSecondary).toBe(false)
    expect(applied).toEqual([false])
  })

  it('keeps the previous draft available while regenerating', async () => {
    let fetchCount = 0
    let releaseSecondRequest: (() => void) | undefined
    const draftEvent = JSON.stringify({
      type: 'draft',
      status: 'completed',
      draft: {
        contract_version: 'ai-trend-draft-v1',
        status: 'complete',
        curves: [
          {
            condition: { dimension: 'project', value: 'alpha', includeSecondary: false, operator: '' },
            label: 'Alpha',
            match_status: 'exact',
            reason: '正式项目',
            selected: true,
            sub_query_ids: ['projects'],
          },
        ],
      },
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        fetchCount += 1
        if (fetchCount === 1) {
          return new Response(`${draftEvent}\n${JSON.stringify({ type: 'done', status: 'success' })}\n`)
        }
        await new Promise<void>((resolve) => {
          releaseSecondRequest = resolve
        })
        return new Response(`${draftEvent}\n${JSON.stringify({ type: 'done', status: 'success' })}\n`)
      }),
    )
    const state = createAITrendDraftState()
    await state.submit('哪些项目')
    expect(state.draft?.curves).toHaveLength(1)

    const regeneration = state.submit('哪些技术')
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(state.status).toBe('running')
    expect(state.draft?.curves[0]?.condition.value).toBe('alpha')
    expect(state.draftFromPreviousRequest).toBe(true)
    const applied: string[] = []
    state.applySelected((condition) => applied.push(condition.value))
    expect(applied).toEqual(['alpha'])
    expect(state.assistantMessage).toBe('')
    releaseSecondRequest?.()
    await regeneration
    expect(state.draft?.curves).toHaveLength(1)
  })

  it('supports a successful guidance response without a draft', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          [
            JSON.stringify({ type: 'assistant_message', status: 'running', delta: '你好，' }),
            JSON.stringify({ type: 'assistant_message', status: 'running', delta: '可以查看趋势。' }),
            JSON.stringify({ type: 'assistant_message', status: 'completed' }),
            JSON.stringify({ type: 'done', status: 'success' }),
          ].join('\n') + '\n',
          { headers: { 'Content-Type': 'application/x-ndjson' } },
        ),
      ),
    )
    const state = createAITrendDraftState()

    await state.submit('你好')

    expect(state.status).toBe('success')
    expect(state.assistantMessage).toBe('你好，可以查看趋势。')
    expect(state.draft).toBeUndefined()
  })

  it('collapses tool activity as soon as the first summary delta arrives', async () => {
    const encoder = new TextEncoder()
    let streamController: ReadableStreamDefaultController<Uint8Array> | undefined
    let markStreamReady: (() => void) | undefined
    const streamReady = new Promise<void>((resolve) => {
      markStreamReady = resolve
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          new ReadableStream({
            start(controller) {
              streamController = controller
              controller.enqueue(
                encoder.encode(
                  [
                    JSON.stringify({ type: 'operation', status: 'running', tool: 'rank_trend_values' }),
                    JSON.stringify({ type: 'assistant_message', status: 'running', delta: '第一段摘要' }),
                  ].join('\n') + '\n',
                ),
              )
              markStreamReady?.()
            },
          }),
          { headers: { 'Content-Type': 'application/x-ndjson' } },
        ),
      ),
    )
    const state = createAITrendDraftState()
    const submission = state.submit('哪些项目的岗位最多？')

    try {
      await streamReady
      await vi.waitFor(() => expect(state.assistantMessage).toBe('第一段摘要'))
      expect(state.status).toBe('running')
      expect(state.operations).toHaveLength(1)
      expect(state.operationsExpanded).toBe(false)

      state.operationsExpanded = true
      streamController?.enqueue(
        encoder.encode(
          `${JSON.stringify({ type: 'assistant_message', status: 'running', delta: '第二段摘要' })}\n`,
        ),
      )
      await vi.waitFor(() => expect(state.assistantMessage).toBe('第一段摘要第二段摘要'))
      expect(state.operationsExpanded).toBe(true)
    } finally {
      streamController?.enqueue(
        encoder.encode(`${JSON.stringify({ type: 'done', status: 'success' })}\n`),
      )
      streamController?.close()
      await submission
    }
  })

  it('publishes a draft before the pending summary display queue has finished', async () => {
    const frames = createFrameScheduler()
    const encoder = new TextEncoder()
    const draft = {
      contract_version: 'ai-trend-draft-v1',
      status: 'complete',
      curves: [
        {
          condition: {
            dimension: 'project',
            value: 'game.varsapura',
            includeSecondary: false,
            operator: '',
          },
          label: 'Varsapura',
          match_status: 'exact',
          reason: '按最近一个月平均每日活跃岗位数排序。',
          selected: true,
          sub_query_ids: ['projects'],
        },
      ],
    }
    let streamController: ReadableStreamDefaultController<Uint8Array> | undefined
    let markStreamReady: (() => void) | undefined
    const streamReady = new Promise<void>((resolve) => {
      markStreamReady = resolve
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          new ReadableStream({
            start(controller) {
              streamController = controller
              controller.enqueue(
                encoder.encode(
                  [
                    JSON.stringify({
                      type: 'assistant_message',
                      status: 'running',
                      delta: '摘要仍在逐字显示。',
                    }),
                    JSON.stringify({ type: 'draft', status: 'completed', draft }),
                  ].join('\n') + '\n',
                ),
              )
              markStreamReady?.()
            },
          }),
          { headers: { 'Content-Type': 'application/x-ndjson' } },
        ),
      ),
    )
    const state = createAITrendDraftState({
      requestFrame: frames.requestFrame,
      cancelFrame: frames.cancelFrame,
    })
    const submission = state.submit('哪些项目的岗位最多？')

    try {
      await streamReady
      await vi.waitFor(() => expect(state.assistantMessage).toBe('摘要仍在逐字显示。'))
      expect(state.displayedAssistantMessage).toBe('')
      expect(state.status).toBe('running')
      expect(state.draft).toEqual(draft)
      expect(state.draftFromPreviousRequest).toBe(false)
    } finally {
      streamController?.enqueue(
        encoder.encode(`${JSON.stringify({ type: 'done', status: 'success' })}\n`),
      )
      streamController?.close()
      await submission
    }
  })

  it('reveals an assistant delta progressively in its original character order', async () => {
    const frames = createFrameScheduler()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          [
            JSON.stringify({ type: 'assistant_message', status: 'running', delta: '甲😀乙' }),
            JSON.stringify({ type: 'done', status: 'success' }),
          ].join('\n') + '\n',
        ),
      ),
    )
    const state = createAITrendDraftState({
      requestFrame: frames.requestFrame,
      cancelFrame: frames.cancelFrame,
    })

    await state.submit('逐字显示')

    expect(state.assistantMessage).toBe('甲😀乙')
    expect(state.displayedAssistantMessage).toBe('')
    expect(frames.flushNext()).toBe(true)
    expect(state.displayedAssistantMessage).toBe('甲')
    expect(frames.flushNext()).toBe(true)
    expect(state.displayedAssistantMessage).toBe('甲😀')
    frames.flushAll()
    expect(state.displayedAssistantMessage).toBe('甲😀乙')
  })

  it('discards unseen characters from an earlier request before a new request starts', async () => {
    const frames = createFrameScheduler()
    const response = (delta: string) =>
      new Response(
        [
          JSON.stringify({ type: 'assistant_message', status: 'running', delta }),
          JSON.stringify({ type: 'done', status: 'success' }),
        ].join('\n') + '\n',
      )
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValueOnce(response('旧内容')).mockResolvedValueOnce(response('新内容')),
    )
    const state = createAITrendDraftState({
      requestFrame: frames.requestFrame,
      cancelFrame: frames.cancelFrame,
    })

    await state.submit('第一次')
    expect(frames.flushNext()).toBe(true)
    expect(state.displayedAssistantMessage).toBe('旧')

    await state.submit('第二次')
    expect(state.displayedAssistantMessage).toBe('')
    frames.flushAll()
    expect(state.displayedAssistantMessage).toBe('新内容')
  })

  it('keeps visible characters but discards the pending display queue when stopped', async () => {
    const frames = createFrameScheduler()
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          [
            JSON.stringify({ type: 'assistant_message', status: 'running', delta: '已显示的内容' }),
            JSON.stringify({ type: 'done', status: 'success' }),
          ].join('\n') + '\n',
        ),
      ),
    )
    const state = createAITrendDraftState({
      requestFrame: frames.requestFrame,
      cancelFrame: frames.cancelFrame,
    })

    await state.submit('停止显示')
    expect(frames.flushNext()).toBe(true)
    expect(state.displayedAssistantMessage).toBe('已')

    state.stop()
    frames.flushAll()
    expect(state.displayedAssistantMessage).toBe('已')
  })

  it('keeps the previous draft when a new request fails or succeeds without a chart', async () => {
    const draft = {
      contract_version: 'ai-trend-draft-v1',
      status: 'complete',
      curves: [{ condition: { dimension: 'project', value: 'alpha' }, label: 'Alpha', match_status: 'exact', reason: '正式项目', selected: true, sub_query_ids: ['q'] }],
    }
    const response = (events: object[]) => new Response(events.map((event) => JSON.stringify(event)).join('\n') + '\n')
    vi.stubGlobal('fetch', vi.fn()
      .mockResolvedValueOnce(response([{ type: 'draft', status: 'completed', draft }, { type: 'done', status: 'success' }]))
      .mockResolvedValueOnce(response([{ type: 'done', status: 'failure', error: { code: 'backend_failure', message: '失败' } }]))
      .mockResolvedValueOnce(response([{ type: 'assistant_message', status: 'running', delta: '当前统计结果' }, { type: 'done', status: 'success' }]))
    )
    const state = createAITrendDraftState()
    await state.submit('第一次')
    await state.submit('失败的请求')
    expect(state.status).toBe('failure')
    expect(state.draft?.curves[0]?.condition.value).toBe('alpha')
    expect(state.draftFromPreviousRequest).toBe(true)
    await state.submit('只有统计的请求')
    expect(state.status).toBe('success')
    expect(state.draft?.curves[0]?.condition.value).toBe('alpha')
    expect(state.draftFromPreviousRequest).toBe(true)
    expect(state.assistantMessage).toBe('当前统计结果')
  })

  it('retains every streamed ranking page without the chart limit', async () => {
    const ranking = Array.from({ length: 125 }, (_, index) => ({
      type: 'assistant_message', status: 'running', delta: `${index + 1}. 项目 ${index + 1}\n`,
    }))
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      [...ranking, { type: 'assistant_message', status: 'completed' }, { type: 'done', status: 'success' }]
        .map((event) => JSON.stringify(event)).join('\n') + '\n',
    )))
    const state = createAITrendDraftState()
    await state.submit('全部项目排名')
    expect(state.status).toBe('success')
    expect(state.assistantMessage).toContain('1. 项目 1\n')
    expect(state.assistantMessage).toContain('125. 项目 125\n')
  })

  it('does not claim an interrupted ranking is complete', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      `${JSON.stringify({ type: 'assistant_message', status: 'running', delta: '项目排名：共 125 项，计划展示 125 项。\n1. 项目 1\n' })}\n`,
    )))
    const state = createAITrendDraftState()
    await state.submit('全部项目排名')
    expect(state.status).toBe('partial')
    expect(state.assistantMessage).toContain('1. 项目 1')
    expect(state.assistantMessageWarning).toContain('未完整接收')
  })

  it('restores the previous draft when a request is cancelled', async () => {
    const draft = { contract_version: 'ai-trend-draft-v1', status: 'complete', curves: [{ condition: { dimension: 'project', value: 'alpha' }, label: 'Alpha', match_status: 'exact', reason: '正式项目', selected: true, sub_query_ids: ['q'] }] }
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(`${JSON.stringify({ type: 'draft', status: 'completed', draft })}\n${JSON.stringify({ type: 'done', status: 'success' })}\n`))
      .mockImplementationOnce((_url: string, options: RequestInit) => new Promise((_resolve, reject) => {
        options.signal?.addEventListener('abort', () => reject(new DOMException('Cancelled', 'AbortError')))
      }))
    vi.stubGlobal('fetch', fetchMock)
    const state = createAITrendDraftState()
    await state.submit('第一次')
    const pending = state.submit('第二次')
    await Promise.resolve()
    state.stop()
    await pending
    expect(state.status).toBe('stopped')
    expect(state.draft?.curves[0]?.condition.value).toBe('alpha')
    expect(state.draftFromPreviousRequest).toBe(true)
  })

  it('keeps the previous draft when a stopped request sent a partial draft', async () => {
    const draft = (value: string) => ({ contract_version: 'ai-trend-draft-v1', status: 'complete', curves: [{ condition: { dimension: 'project', value }, label: value, match_status: 'exact', reason: '正式项目', selected: true, sub_query_ids: ['q'] }] })
    const response = (events: object[]) => new Response(events.map((event) => JSON.stringify(event)).join('\n') + '\n')
    vi.stubGlobal('fetch', vi.fn()
      .mockResolvedValueOnce(response([{ type: 'draft', status: 'completed', draft: draft('alpha') }, { type: 'done', status: 'success' }]))
      .mockResolvedValueOnce(response([{ type: 'draft', status: 'partial', draft: draft('beta') }, { type: 'done', status: 'user_stopped' }]))
    )
    const state = createAITrendDraftState()
    await state.submit('第一次')
    await state.submit('被停止的第二次')
    expect(state.status).toBe('stopped')
    expect(state.draft?.curves[0]?.condition.value).toBe('alpha')
    expect(state.draftFromPreviousRequest).toBe(true)
  })
})
