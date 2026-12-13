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
	ReqBodyProductFeed            = "product_feed"
	CtxDevice                     = "device"
	ReqBodyCreateSupplier         = "create_supplier"
	ReqBodyCreatePurchaseOrder    = "create_purchase_order"
	ReqBodyReplaceOrderLines      = "replace_order_lines"
	ReqBodyStockEvent             = "stock_event"
	ReqBodyOrderID                = "order_id"
	ReqBodyExpiringStock          = "expiring_stock"
	ReqBodyRecordWaste            = "record_waste"
	ReqBodyStartStockCount        = "start_stock_count"
	ReqBodyRecordCounts           = "record_counts"
	ReqBodyCountID                = "count_id"
	ReqBodyRedeemPoints           = "redeem_points"
	ReqBodyAdjustPoints           = "adjust_points"
	CtxRequestID                  = "request_id"
	ReqBodySetConsent             = "set_consent"
	ReqBodyInboundMessage         = "inbound_message"
	ReqBodySetSegment             = "set_segment"
	ReqBodyAtRisk                 = "at_risk"
)

const MaxSyncBodyBytes = 5 << 20
