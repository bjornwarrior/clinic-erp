// Kontrak baca jurnal akuntansi otomatis untuk panel detail dokumen dan alur rantai pasok.

export type DecimalValue = string | number

export interface JournalLine {
  id: string
  line_number: number
  account_id: number
  account_code: string
  account_name: string
  account_type: string
  normal_balance: string
  outlet_id: number | null
  outlet_name: string | null
  debit_amount: DecimalValue
  credit_amount: DecimalValue
  vendor_id: number | null
  vendor_name: string | null
  device_id: number | null
  device_name: string | null
  payment_method_id: number | null
  payment_method_name: string | null
  payment_gateway_id: number | null
  payment_gateway_name: string | null
  bank_id: number | null
  bank_name: string | null
  tax_rate_id: number | null
  tax_rate_code: string | null
  reference_item_type: string | null
  memo: string | null
}

export interface JournalEntry {
  id: string
  company_id: number
  company_name: string
  period_id: number
  journal_number: string
  transaction_date: string
  posting_date: string
  entry_type: string
  status: string
  is_reversed: boolean
  reversal_of_entry_id: string | null
  reversal_reason: string | null
  source_module: string
  source_document_type: string | null
  source_document_id: string | null
  source_document_number: string | null
  event_type: string
  currency_code: string
  exchange_rate: DecimalValue
  total_debit_amount: DecimalValue
  total_credit_amount: DecimalValue
  description: string
  posted_at: string | null
  posted_by_user_id: string | null
  created_by_user_id: string
  created_at: string
  lines: JournalLine[]
}
