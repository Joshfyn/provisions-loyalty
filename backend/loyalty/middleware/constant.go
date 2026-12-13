package middleware

const (
	ReqBodyLookupOrCreateCustomer = "lookup_or_create_customer"
	ReqBodyCustomerSummary        = "customer_summary"
	ReqBodySyncTransactions       = "sync_transactions"
	ReqBodyCreateProduct          = "create_product"
	ReqBodyUpdateProduct          = "update_product"
	ReqBodyLookup                 = "lookup"
	ReqBodyCreateCategory         = "create_category"
	ReqBodyListStock              = "list_stock"
)

const MaxSyncBodyBytes = 5 << 20
