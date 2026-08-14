package api

import "testing"

func TestRegistrationCaptchaOnlyProtectsVerifyCodeSend(t *testing.T) {
	if !registrationCaptchaRequired(true, registrationCaptchaSendVerifyCode) {
		t.Fatal("enabled registration captcha must protect verification-code sending")
	}
	if registrationCaptchaRequired(true, registrationCaptchaSubmit) {
		t.Fatal("registration submit must not require a second captcha")
	}
	if registrationCaptchaRequired(false, registrationCaptchaSendVerifyCode) {
		t.Fatal("disabled registration captcha must not protect verification-code sending")
	}
}
