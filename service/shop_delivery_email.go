package service

import (
	"context"
	"errors"
	"html"
	"net/url"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

type shopOrderEmailHandler struct {
	taskType string
	subject  string
	body     string
}

func (h shopOrderEmailHandler) Type() string { return h.taskType }

func (h shopOrderEmailHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	var payload model.ShopOrderEmailPayload
	if err := task.DecodePayload(&payload); err != nil {
		failSystemTask(task, runnerID, errors.New("invalid shop order email task"))
		return
	}
	order, err := model.GetShopOrderForEmail(ctx, payload.OrderNo, h.taskType)
	if err != nil {
		failSystemTask(task, runnerID, errors.New("shop order for email is unavailable"))
		return
	}
	recipient, ok := model.NormalizeShopContactEmail(order.ContactEmail)
	if !ok {
		failSystemTask(task, runnerID, errors.New("shop order email has no valid recipient"))
		return
	}

	lang := ""
	if order.UserId > 0 {
		lang = model.GetUserLanguage(order.UserId)
	}
	subject, content := h.message(order, lang)

	if err := ctx.Err(); err != nil {
		failSystemTask(task, runnerID, err)
		return
	}
	if err := common.SendEmail(subject, recipient, content); err != nil {
		failSystemTask(task, runnerID, errors.New("could not send the shop order email"))
		return
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, model.SystemTaskStatusSucceeded, nil, ""); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}

func (h shopOrderEmailHandler) message(order *model.ShopOrder, lang string) (string, string) {
	rechargeCompleted := h.taskType == model.SystemTaskTypeShopDeliveryEmail && order.ProductType == model.ShopProductOpenAI
	subjectKey, bodyKey := h.subject, h.body
	if rechargeCompleted {
		subjectKey, bodyKey = i18n.MsgEmailShopRechargeCompletedSubject, i18n.MsgEmailShopRechargeCompletedBody
	}
	subject := i18n.Translate(lang, subjectKey)
	notice := i18n.Translate(lang, bodyKey, map[string]any{
		"OrderNo": order.OrderNo,
		"Product": order.ProductName,
	})
	content := "<p>" + html.EscapeString(notice) + "</p>"
	if rechargeCompleted {
		return subject, content
	}
	if u, err := url.Parse(system_setting.ServerAddress); err == nil && u.Host != "" && u.User == nil &&
		(u.Scheme == "http" || u.Scheme == "https") {
		u = u.JoinPath("shop")
		u.Fragment = ""
		orderParam := "order"
		if order.UserId == 0 {
			orderParam = "guest_order"
		}
		u.RawQuery = url.Values{orderParam: {order.OrderNo}}.Encode()
		label := i18n.Translate(lang, i18n.MsgEmailShopOrderLink)
		content += `<p><a href="` + html.EscapeString(u.String()) + `">` + html.EscapeString(label) + "</a></p>"
	}
	return subject, content
}

func init() {
	RegisterSystemTaskHandler(shopOrderEmailHandler{
		taskType: model.SystemTaskTypeShopDeliveryEmail,
		subject:  i18n.MsgEmailShopDeliveredSubject,
		body:     i18n.MsgEmailShopDeliveredBody,
	})
	RegisterSystemTaskHandler(shopOrderEmailHandler{
		taskType: model.SystemTaskTypeShopPaymentEmail,
		subject:  i18n.MsgEmailShopPaidSubject,
		body:     i18n.MsgEmailShopPaidBody,
	})
}
