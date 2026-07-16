package ordergrpc

import (
	"context"
	"errors"

	orderv1 "github.com/summer/quick_match/api/order/v1"
	"github.com/summer/quick_match/internal/order"
	symbolrules "github.com/summer/quick_match/internal/symbol"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Submitter interface {
	SubmitLimitOrder(context.Context, order.SubmitRequest) (order.NormalizedOrder, error)
	CancelOrder(context.Context, order.CancelRequest) (order.NormalizedCancel, error)
	AmendLimitOrder(context.Context, order.AmendRequest) (order.NormalizedAmend, error)
}

type Server struct {
	orderv1.UnimplementedOrderServiceServer

	submitter Submitter
}

func NewServer(submitter Submitter) *Server {
	return &Server{submitter: submitter}
}

func (s *Server) SubmitLimitOrder(ctx context.Context, req *orderv1.SubmitLimitOrderRequest) (*orderv1.SubmitLimitOrderResponse, error) {
	if s.submitter == nil {
		return nil, status.Error(codes.FailedPrecondition, "order submitter is not configured")
	}

	side, err := toOrderSide(req.GetSide())
	if err != nil {
		return nil, err
	}

	normalized, err := s.submitter.SubmitLimitOrder(ctx, order.SubmitRequest{
		UserID:              req.GetUserId(),
		AccountGroupID:      req.GetAccountGroupId(),
		OrderID:             req.GetOrderId(),
		Symbol:              req.GetSymbol(),
		Side:                side,
		TimeInForce:         toOrderTimeInForce(req.GetTimeInForce()),
		PostOnly:            req.GetPostOnly(),
		SelfTradePrevention: toOrderSelfTradePrevention(req.GetSelfTradePrevention()),
		Price:               req.GetPrice(),
		Quantity:            req.GetQuantity(),
		ExpiresAtMillis:     req.GetExpiresAtMillis(),
	})
	if err != nil {
		return nil, toStatusError(err)
	}

	return &orderv1.SubmitLimitOrderResponse{
		OrderId:             normalized.ID,
		AccountGroupId:      normalized.AccountGroupID,
		Symbol:              normalized.Symbol,
		Side:                fromOrderSide(normalized.Side),
		PriceInt:            normalized.Price,
		QuantityInt:         normalized.Quantity,
		RemainingQty:        normalized.RemainingQty,
		TimeInForce:         fromOrderTimeInForce(normalized.TimeInForce),
		ExpiresAtMillis:     normalized.ExpiresAtMillis,
		PostOnly:            normalized.PostOnly,
		SelfTradePrevention: fromOrderSelfTradePrevention(normalized.SelfTradePrevention),
	}, nil
}

func (s *Server) CancelOrder(ctx context.Context, req *orderv1.CancelOrderRequest) (*orderv1.CancelOrderResponse, error) {
	if s.submitter == nil {
		return nil, status.Error(codes.FailedPrecondition, "order submitter is not configured")
	}

	normalized, err := s.submitter.CancelOrder(ctx, order.CancelRequest{
		UserID:         req.GetUserId(),
		AccountGroupID: req.GetAccountGroupId(),
		OrderID:        req.GetOrderId(),
		Symbol:         req.GetSymbol(),
	})
	if err != nil {
		return nil, toStatusError(err)
	}

	return &orderv1.CancelOrderResponse{
		OrderId:        normalized.OrderID,
		Symbol:         normalized.Symbol,
		AccountGroupId: normalized.AccountGroupID,
		Status:         "ACCEPTED",
	}, nil
}

func (s *Server) AmendLimitOrder(ctx context.Context, req *orderv1.AmendLimitOrderRequest) (*orderv1.AmendLimitOrderResponse, error) {
	if s.submitter == nil {
		return nil, status.Error(codes.FailedPrecondition, "order submitter is not configured")
	}

	normalized, err := s.submitter.AmendLimitOrder(ctx, order.AmendRequest{
		UserID:         req.GetUserId(),
		AccountGroupID: req.GetAccountGroupId(),
		OrderID:        req.GetOrderId(),
		Symbol:         req.GetSymbol(),
		Price:          req.GetPrice(),
		Quantity:       req.GetQuantity(),
	})
	if err != nil {
		return nil, toStatusError(err)
	}

	return &orderv1.AmendLimitOrderResponse{
		OrderId:        normalized.OrderID,
		Symbol:         normalized.Symbol,
		PriceInt:       normalized.Price,
		QuantityInt:    normalized.Quantity,
		AccountGroupId: normalized.AccountGroupID,
		Status:         "ACCEPTED",
	}, nil
}

func toOrderSide(side orderv1.Side) (order.Side, error) {
	switch side {
	case orderv1.Side_SIDE_BUY:
		return order.SideBuy, nil
	case orderv1.Side_SIDE_SELL:
		return order.SideSell, nil
	default:
		return "", status.Error(codes.InvalidArgument, "side must be SIDE_BUY or SIDE_SELL")
	}
}

func fromOrderSide(side order.Side) orderv1.Side {
	switch side {
	case order.SideBuy:
		return orderv1.Side_SIDE_BUY
	case order.SideSell:
		return orderv1.Side_SIDE_SELL
	default:
		return orderv1.Side_SIDE_UNSPECIFIED
	}
}

func toOrderTimeInForce(timeInForce orderv1.TimeInForce) order.TimeInForce {
	switch timeInForce {
	case orderv1.TimeInForce_TIME_IN_FORCE_IOC:
		return order.TimeInForceIOC
	case orderv1.TimeInForce_TIME_IN_FORCE_FOK:
		return order.TimeInForceFOK
	case orderv1.TimeInForce_TIME_IN_FORCE_GTD:
		return order.TimeInForceGTD
	case orderv1.TimeInForce_TIME_IN_FORCE_GTC,
		orderv1.TimeInForce_TIME_IN_FORCE_UNSPECIFIED:
		return order.TimeInForceGTC
	default:
		return order.TimeInForce(timeInForce.String())
	}
}

func fromOrderTimeInForce(timeInForce order.TimeInForce) orderv1.TimeInForce {
	switch timeInForce {
	case order.TimeInForceGTC:
		return orderv1.TimeInForce_TIME_IN_FORCE_GTC
	case order.TimeInForceIOC:
		return orderv1.TimeInForce_TIME_IN_FORCE_IOC
	case order.TimeInForceFOK:
		return orderv1.TimeInForce_TIME_IN_FORCE_FOK
	case order.TimeInForceGTD:
		return orderv1.TimeInForce_TIME_IN_FORCE_GTD
	default:
		return orderv1.TimeInForce_TIME_IN_FORCE_UNSPECIFIED
	}
}

func toOrderSelfTradePrevention(stp orderv1.SelfTradePrevention) order.SelfTradePrevention {
	switch stp {
	case orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_MAKER:
		return order.SelfTradePreventionCancelMaker
	case orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_BOTH:
		return order.SelfTradePreventionCancelBoth
	case orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_TAKER,
		orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_UNSPECIFIED:
		return order.SelfTradePreventionCancelTaker
	default:
		return order.SelfTradePrevention(stp.String())
	}
}

func fromOrderSelfTradePrevention(stp order.SelfTradePrevention) orderv1.SelfTradePrevention {
	switch stp {
	case order.SelfTradePreventionCancelTaker:
		return orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_TAKER
	case order.SelfTradePreventionCancelMaker:
		return orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_MAKER
	case order.SelfTradePreventionCancelBoth:
		return orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_BOTH
	default:
		return orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_UNSPECIFIED
	}
}

func toStatusError(err error) error {
	switch {
	case errors.Is(err, order.ErrRiskRejected):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, order.ErrRateLimited):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, order.ErrInvalidOrder),
		errors.Is(err, order.ErrSymbolUnavailable),
		errors.Is(err, symbolrules.ErrInvalidSymbol),
		errors.Is(err, symbolrules.ErrInvalidDecimal),
		errors.Is(err, symbolrules.ErrPrecision):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, order.ErrSymbolProvider),
		errors.Is(err, order.ErrIDGenerator),
		errors.Is(err, order.ErrProducer),
		errors.Is(err, order.ErrRiskUnavailable):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
