import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPayload } from '../keys'
import { newSmartPolicy, smartReceipt } from '../smartKeys'

const client = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: client }))

describe('smart creation recovery', () => {
  const operation = crypto.randomUUID()
  const snapshot = createPayload('fixture', 31, undefined, ['192.0.2.1'], ['192.0.2.2'], 1, 7,
    { rate_limit_5h: 1, rate_limit_1d: 2, rate_limit_7d: 3 }, { ...newSmartPolicy(31), groups: [31, 32] })
  beforeEach(() => { vi.resetAllMocks() })

  it('sends the entire submitted snapshot to the verifier', async () => {
    client.post.mockResolvedValue({ data: { id: 21, contract: 2, verified: true } })
    await expect(smartReceipt(operation, snapshot)).resolves.toBe(21)
    expect(client.post).toHaveBeenCalledWith('/keys/smart/receipt', {
      smart_request_id: operation, name: 'fixture', group_id: 31, quota: 1, expires_in_days: 7,
      ip_whitelist: ['192.0.2.1'], ip_blacklist: ['192.0.2.2'], rate_limit_5h: 1, rate_limit_1d: 2,
      rate_limit_7d: 3, smart_policy: snapshot.smart_policy
    })
  })

  it('never promotes an old receipt or a failed verification to success', async () => {
    for (const verified of [undefined, false, 'true']) {
      client.post.mockResolvedValueOnce({ data: { id: 21, contract: 2, verified } })
      await expect(smartReceipt(operation, snapshot)).rejects.toThrow()
    }
    client.post.mockRejectedValueOnce({ status: 404 })
    await expect(smartReceipt(operation, snapshot)).rejects.toMatchObject({ status: 404 })
    expect(client.get).not.toHaveBeenCalled()
    client.get.mockResolvedValue({ data: { id: 21, contract: 2 } })
    await expect(smartReceipt(operation)).resolves.toBe(21)
    expect(client.get).toHaveBeenCalledWith('/keys/smart/receipt', { params: { operation, intent: 'lookup' } })
  })
})
