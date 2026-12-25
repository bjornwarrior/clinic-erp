import { apiClient, type ApiEnvelope } from '../../api/client'
import type { JournalEntry } from './types'

export const accountingApi = {
  journalsBySource: async (sourceDocumentType: string, sourceDocumentId: string) => {
    const res = await apiClient.get<ApiEnvelope<JournalEntry[]>>('/accounting/journals/by-source', {
      params: {
        source_document_type: sourceDocumentType,
        source_document_id: sourceDocumentId,
      },
    })
    return res.data.data ?? []
  },
}
