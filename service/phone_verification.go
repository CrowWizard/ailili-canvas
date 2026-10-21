package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	dysmsapi "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/alibabacloud-go/tea/dara"
)

// SendPhoneVerification sends a real Aliyun SMS after durable quota reservation.
// Only a successful SendSms response activates the stored verification digest.
func SendPhoneVerification(ctx context.Context, userID, phone string) error {
	phone, err := canonicalVerificationPhone(phone)
	if err != nil {
		return err
	}
	if strings.TrimSpace(userID) == "" {
		return safeMessageError{message: "请先登录"}
	}
	settings, err := promotionSettings()
	if err != nil {
		return safeMessageError{message: "读取短信服务配置失败，请稍后重试"}
	}
	if err := phoneSMSConfigurationError(settings); err != nil {
		return err
	}
	secret := config.Cfg.JWTSecret
	if strings.TrimSpace(secret) == "" {
		return safeMessageError{message: "手机验证安全密钥未配置，请联系管理员设置 JWT_SECRET"}
	}
	client, err := dysmsapi.NewClient(&openapiutil.Config{
		AccessKeyId: dara.String(strings.TrimSpace(settings.AliyunAccessKeyID)),
		AccessKeySecret: dara.String(settings.AliyunAccessKeySecret),
		Endpoint: dara.String("dysmsapi.aliyuncs.com"),
		RegionId: dara.String("cn-hangzhou"),
		Protocol: dara.String("https"),
		ConnectTimeout: dara.Int(5000),
		ReadTimeout: dara.Int(10000),
	})
	if err != nil {
		return safeMessageError{message: "阿里云短信服务初始化失败，请联系管理员检查配置"}
	}
	value, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return safeMessageError{message: "生成手机验证码失败，请稍后重试"}
	}
	code := fmt.Sprintf("%06d", value.Int64())
	var nonceBytes [16]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil {
		return safeMessageError{message: "生成手机验证码失败，请稍后重试"}
	}
	nonce := hex.EncodeToString(nonceBytes[:])
	codeHash := nonce + ":" + phoneVerificationDigest(secret, userID, phone, code, nonce)
	if err := repository.ReservePhoneVerification(ctx, userID, phone, codeHash); err != nil {
		return phoneVerificationError(err)
	}
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	response, sendErr := client.SendSmsWithContext(sendCtx, &dysmsapi.SendSmsRequest{
		PhoneNumbers: dara.String(phone),
		SignName: dara.String(strings.TrimSpace(settings.AliyunSignName)),
		TemplateCode: dara.String(strings.TrimSpace(settings.AliyunTemplateCode)),
		TemplateParam: dara.String(`{"code":"` + code + `"}`),
	}, &dara.RuntimeOptions{
		Autoretry: dara.Bool(false),
		MaxAttempts: dara.Int(1),
		ConnectTimeout: dara.Int(5000),
		ReadTimeout: dara.Int(10000),
	})
	sent := sendErr == nil && response != nil && response.Body != nil && dara.StringValue(response.Body.Code) == "OK"
	// A disconnected HTTP caller must not leave a successful send uncommitted.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	finishErr := repository.FinishPhoneVerificationSend(finishCtx, userID, phone, codeHash, sent)
	if !sent {
		// Provider errors can contain phone numbers, credentials and request bodies.
		return safeMessageError{message: "短信发送失败，请稍后重试或联系管理员检查阿里云短信配置与额度"}
	}
	if finishErr != nil {
		return safeMessageError{message: "短信发送结果保存失败，请稍后重新发送验证码"}
	}
	return nil
}

func VerifyPhone(userID, phone, code string) error {
	phone, err := canonicalVerificationPhone(phone)
	if err != nil {
		return err
	}
	if strings.TrimSpace(userID) == "" {
		return safeMessageError{message: "请先登录"}
	}
	secret := config.Cfg.JWTSecret
	if strings.TrimSpace(secret) == "" {
		return safeMessageError{message: "手机验证安全密钥未配置，请联系管理员设置 JWT_SECRET"}
	}
	code = strings.TrimSpace(code)
	err = repository.ConsumePhoneVerification(userID, phone, func(stored string) bool {
		if len(code) != 6 {
			return false
		}
		for _, digit := range code {
			if digit < '0' || digit > '9' {
				return false
			}
		}
		nonce, digest, ok := strings.Cut(stored, ":")
		if !ok || len(nonce) != 32 || len(digest) != sha256.Size*2 {
			return false
		}
		expected := phoneVerificationDigest(secret, userID, phone, code, nonce)
		return hmac.Equal([]byte(digest), []byte(expected))
	})
	return phoneVerificationError(err)
}

func canonicalVerificationPhone(phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if strings.HasPrefix(phone, "+86") {
		phone = strings.TrimPrefix(phone, "+86")
	}
	if len(phone) != 11 || phone[0] != '1' || phone[1] < '3' || phone[1] > '9' {
		return "", safeMessageError{message: "请输入中国大陆 11 位手机号，可使用 +86 前缀"}
	}
	for i := range phone {
		if phone[i] < '0' || phone[i] > '9' {
			return "", safeMessageError{message: "请输入中国大陆 11 位手机号，可使用 +86 前缀"}
		}
	}
	return phone, nil
}

func phoneVerificationDigest(secret, userID, phone, code, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	for _, part := range []string{"canvas-phone-verification-v1", userID, phone, nonce, code} {
		_, _ = io.WriteString(mac, part)
		_, _ = mac.Write([]byte{0})
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func phoneSMSConfigurationError(settings model.PromotionSettings) error {
	if strings.TrimSpace(settings.AliyunAccessKeyID) == "" || strings.TrimSpace(settings.AliyunAccessKeySecret) == "" ||
		strings.TrimSpace(settings.AliyunSignName) == "" || strings.TrimSpace(settings.AliyunTemplateCode) == "" {
		return safeMessageError{message: "短信服务尚未配置，请联系管理员填写阿里云 AccessKey ID、AccessKey Secret、短信签名和验证码模板（变量 code）"}
	}
	return nil
}

func phoneVerificationError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrPhoneVerificationUser):
		return safeMessageError{message: "登录账号无效或已被禁用"}
	case errors.Is(err, repository.ErrPhoneVerificationBound):
		return safeMessageError{message: "账号已绑定手机号，不能重复验证或换绑"}
	case errors.Is(err, repository.ErrPhoneVerificationTaken):
		return safeMessageError{message: "该手机号已被其他账号绑定"}
	case errors.Is(err, repository.ErrPhoneVerificationThrottle):
		return safeMessageError{message: "验证码发送过于频繁，请间隔 60 秒后重试"}
	case errors.Is(err, repository.ErrPhoneVerificationDailyLimit):
		return safeMessageError{message: "账号或手机号今日发送次数已达 10 次，请明日再试"}
	case errors.Is(err, repository.ErrPhoneVerificationAttempts):
		return safeMessageError{message: "验证码错误次数已达 5 次，请重新发送验证码"}
	case errors.Is(err, repository.ErrPhoneVerificationExpired):
		return safeMessageError{message: "验证码已过期，请重新发送"}
	case errors.Is(err, repository.ErrPhoneVerificationInvalid):
		return safeMessageError{message: "验证码错误或尚未成功发送，请重新获取后验证"}
	default:
		return safeMessageError{message: "手机验证服务暂时不可用，请稍后重试"}
	}
}
