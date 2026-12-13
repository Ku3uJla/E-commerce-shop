package repository

import "context"

type AnalyticsSummary struct {
	TotalOrders        int64   `json:"totalOrders"`
	CreatedOrders      int64   `json:"createdOrders"`
	PaidOrders         int64   `json:"paidOrders"`
	CancelledOrders    int64   `json:"cancelledOrders"`
	PaidAmount         int64   `json:"paidAmount"`
	AverageOrderAmount float64 `json:"averageOrderAmount"`
}

func (p *Projection) Summary(ctx context.Context) (AnalyticsSummary, error) {
	var summary AnalyticsSummary
	err := p.db.WithContext(ctx).Raw(`
		SELECT COUNT(*) AS total_orders,
		       COUNT(*) FILTER (WHERE status = 'PENDING') AS created_orders,
		       COUNT(*) FILTER (WHERE status IN ('CONFIRMED', 'SHIPPED', 'DELIVERED')) AS paid_orders,
		       COUNT(*) FILTER (WHERE status = 'CANCELLED') AS cancelled_orders,
		       COALESCE(SUM(total) FILTER (WHERE status IN ('CONFIRMED', 'SHIPPED', 'DELIVERED')), 0) AS paid_amount,
		       COALESCE(ROUND(AVG(total), 2), 0) AS average_order_amount
		FROM order_read_models
	`).Scan(&summary).Error
	return summary, err
}
