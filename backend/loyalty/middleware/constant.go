package middleware

const (
	ReqBodyLookupOrCreateCustomer = "lookup_or_create_customer"
	ReqBodyCustomerSummary        = "customer_summary"
	ReqBodySyncTransactions       = "sync_transactions"
)

const MaxSyncBodyBytes = 5 << 20
