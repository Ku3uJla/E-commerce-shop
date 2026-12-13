// Пакет rabbitmq подписывает сервис заказов на payment.events.
package rabbitmq

import (
	"context"
	"encoding/json"

	"order_service/internal/domain/order"
	"order_service/internal/messaging"
)

// PaymentEventsHandler направляет результаты оплаты в шаги саги заказа.
func PaymentEventsHandler(svc order.Service) messaging.Handler {
	return func(ctx context.Context, env messaging.Envelope) error {
		var p order.PaymentResultPayload
		switch env.Type {
		case order.EventPaymentCompleted:
			if err := json.Unmarshal(env.Payload, &p); err != nil {
				return nil // некорректная нагрузка: повтор не поможет
			}
			return svc.HandlePaymentCompleted(ctx, p.OrderID, p.TransactionID)
		case order.EventPaymentFailed:
			if err := json.Unmarshal(env.Payload, &p); err != nil {
				return nil
			}
			return svc.HandlePaymentFailed(ctx, p.OrderID, p.Reason)
		default:
			return nil // остальные события оплаты заказам не интересны
		}
	}
}
