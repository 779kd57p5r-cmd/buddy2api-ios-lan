// Package upstream CodeBuddy 上游客户端：chat 转发、token 刷新、OAuth、billing、签到、模型列表与指纹头。
package upstream

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"

	"buddy2api-go/internal/auth"
)

const (
	// ideVersion 桌面端版本（WorkBuddy 官方桌面端国内版 5.13.1）。
	// 与上游 workbuddy2api-panel 的 defaultClientVersionCN 对齐：
	// 上游 2026-12 起对 CLI 身份加闸，必须伪装成官方 WorkBuddy 桌面端才过 11128。
	ideVersion              = "5.13.1"
	cliVersion              = "2.185.0"
	stainlessPackageVersion = "7.39.0"
	nodeRuntimeVersion      = "v22.21.1"
	// agentRuntime / agentCore 国内版桌面端内置 CLI 2.185.0 起对话必带的身份头。
	agentRuntime = "local-agent"
	agentCore    = "agent-cli"
)

// userAgent billing/OAuth 等用 CLI 形态 UA（这些接口原有行为，保持不动）。
func userAgent() string {
	if v := strings.TrimSpace(os.Getenv("CB_GATEWAY_USER_AGENT")); v != "" {
		return v
	}
	return fmt.Sprintf("CLI/%s CodeBuddy/%s", cliVersion, cliVersion)
}

// chatUserAgent 对话专用 UA：三段 WorkBuddy 官方桌面端形态
// （WorkBuddy/<ver> WorkBuddy/<ver> CLI/<cli>），与 workbuddy2api-panel 的 defaultCLIUA 对齐。
// 上游 2026-12 起对 CLI 身份加闸，chat 必须用桌面端身份才过 11128。
func chatUserAgent() string {
	if v := strings.TrimSpace(os.Getenv("CB_GATEWAY_CHAT_USER_AGENT")); v != "" {
		return v
	}
	return fmt.Sprintf("WorkBuddy/%s WorkBuddy/%s CLI/%s", ideVersion, ideVersion, cliVersion)
}

func stainlessOS() string {
	if v := strings.TrimSpace(os.Getenv("CB_GATEWAY_STAINLESS_OS")); v != "" {
		return v
	}
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	default:
		return "Linux"
	}
}

// originFor 按 domain 推导 Origin/Referer：含 workbuddy 用国际，否则用中国。
func originFor(domain string) string {
	if strings.Contains(strings.ToLower(domain), "workbuddy") {
		return "https://www.workbuddy.ai"
	}
	return "https://www.codebuddy.cn"
}

// randHex 生成 n 字节的十六进制字符串。
func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// uuidHex 生成无连字符的 uuid hex（32 字符）。
func uuidHex() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return hex.EncodeToString(b)
}

// uuidStd 生成标准 uuid 字符串。
func uuidStd() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func domainHeader(domain string) (string, string) {
	if strings.TrimSpace(domain) != "" {
		return "X-Domain", domain
	}
	return "X-No-Department-Info", "1"
}

func accountHeader(value, header, noHeader string) (string, string) {
	if strings.TrimSpace(value) != "" {
		return header, value
	}
	return noHeader, "1"
}

// commonHeaders 所有 API 共享的通用指纹头（含 B3 追踪头）。
func commonHeaders(domain string) http.Header {
	origin := originFor(domain)
	requestID := uuidHex()
	spanID := randHex(8)
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("X-Requested-With", "XMLHttpRequest")
	h.Set("Origin", origin)
	h.Set("Referer", origin+"/")
	h.Set("X-Product", "SaaS")
	h.Set("User-Agent", userAgent())
	h.Set("X-Request-ID", requestID)
	h.Set("X-B3-TraceId", requestID)
	h.Set("X-B3-SpanId", spanID)
	h.Set("X-B3-Sampled", "1")
	h.Set("b3", fmt.Sprintf("%s-%s-1-", requestID, spanID))
	dk, dv := domainHeader(domain)
	h.Set(dk, dv)
	return h
}

// chatHeaders chat 请求头：伪装成官方 WorkBuddy 桌面端（绝不带 refresh_token）。
//
// 与上游成熟网关 workbuddy2api-panel 的 ChatHeaders 对齐：2026-12 起国内版上游
// 也对「CLI 身份」加了渠道闸（11128 unapproved channel），必须用官方桌面端身份：
// X-IDE-Name/Type=WorkBuddy、X-Agent-Purpose=conversation、X-Agent-Type=main、
// X-Agent-Runtime=local-agent、X-Agent-Core=agent-cli、X-Private-Data=true，
// 以及会话头族（X-Conversation-ID/-Request-ID/-Message-ID 与 X-Request-ID 同值 +
// X-Trace-ID + traceparent）。
func chatHeaders(t *auth.Token) http.Header {
	h := commonHeaders(t.Domain)
	// chat 用桌面端三段 UA（覆盖 commonHeaders 里的 CLI UA）。
	h.Set("User-Agent", chatUserAgent())

	k, v := accountHeader(t.AccessToken, "Authorization", "X-No-Authorization")
	if k == "Authorization" {
		h.Set(k, "Bearer "+v)
	} else {
		h.Set(k, v)
	}

	k, v = accountHeader(t.UID, "X-User-Id", "X-No-User-Id")
	h.Set(k, v)
	k, v = accountHeader(t.EnterpriseID, "X-Enterprise-Id", "X-No-Enterprise-Id")
	h.Set(k, v)
	if t.EnterpriseID != "" {
		h.Set("X-Tenant-Id", t.EnterpriseID)
	}

	// 官方桌面端身份头（用量归属 + 身份）：缺它国内版/国际版都被 11128 拒。
	h.Set("X-Agent-Intent", "craft")
	h.Set("X-Agent-Type", "main")
	h.Set("X-Agent-Purpose", "conversation")
	h.Set("X-Agent-Runtime", agentRuntime)
	h.Set("X-Agent-Core", agentCore)
	h.Set("X-Private-Data", "true")
	h.Set("X-IDE-Type", "WorkBuddy")
	h.Set("X-IDE-Name", "WorkBuddy")
	h.Set("X-IDE-Version", ideVersion)

	// 会话头族：conversation/request/message 三件套 + X-Request-ID 与 message 同值。
	conversationID := uuidStd()
	messageID := uuidHex() // X-Conversation-Message-ID 与 X-Request-ID 同值（官方一致）
	h.Set("X-Conversation-ID", conversationID)
	h.Set("X-Conversation-Request-ID", uuidHex())
	h.Set("X-Conversation-Message-ID", messageID)
	h.Set("X-Request-ID", messageID)
	// 链路头：X-Trace-ID + W3C traceparent（与 b3 族同源）。
	traceID := uuidHex()
	h.Set("X-Trace-ID", traceID)
	h.Set("traceparent", fmt.Sprintf("00-%s-%s-01", traceID, randHex(8)))

	// OpenAI SDK 指纹头（X-Stainless-*），Accept 对齐官方 SDK 的 application/json。
	h.Set("Accept", "application/json")
	h.Set("x-stainless-arch", "arm64")
	h.Set("x-stainless-lang", "js")
	h.Set("x-stainless-os", stainlessOS())
	h.Set("x-stainless-package-version", stainlessPackageVersion)
	h.Set("x-stainless-retry-count", "0")
	h.Set("x-stainless-runtime", "node")
	h.Set("x-stainless-runtime-version", nodeRuntimeVersion)
	return h
}

// billingHeaders 精简指纹：通用子集 + 账号头，无 IDE/SDK/Conversation。
func billingHeaders(t *auth.Token) http.Header {
	h := http.Header{}
	h.Set("Accept", "application/json")
	h.Set("Content-Type", "application/json")
	h.Set("X-Product", "SaaS")
	h.Set("User-Agent", userAgent())
	dk, dv := domainHeader(t.Domain)
	h.Set(dk, dv)

	k, v := accountHeader(t.AccessToken, "Authorization", "X-No-Authorization")
	if k == "Authorization" {
		h.Set(k, "Bearer "+v)
	} else {
		h.Set(k, v)
	}
	k, v = accountHeader(t.UID, "X-User-Id", "X-No-User-Id")
	h.Set(k, v)
	k, v = accountHeader(t.EnterpriseID, "X-Enterprise-Id", "X-No-Enterprise-Id")
	h.Set(k, v)
	if t.EnterpriseID != "" {
		h.Set("X-Tenant-Id", t.EnterpriseID)
	}
	return h
}

// refreshHeaders token 刷新头。X-Refresh-Token 只出现在这里。
func refreshHeaders(t *auth.Token) http.Header {
	h := commonHeaders(t.Domain)
	h.Set("Accept", "application/json")
	h.Set("Cache-Control", "no-cache")
	h.Set("Pragma", "no-cache")
	if t.AccessToken != "" {
		h.Set("Authorization", "Bearer "+t.AccessToken)
	}
	h.Set("X-Refresh-Token", t.RefreshToken)
	h.Set("X-Auth-Refresh-Source", "plugin")
	k, v := accountHeader(t.UID, "X-User-Id", "X-No-User-Id")
	h.Set(k, v)
	k, v = accountHeader(t.EnterpriseID, "X-Enterprise-Id", "X-No-Enterprise-Id")
	h.Set(k, v)
	return h
}

// oauthHeaders OAuth 启动/轮询头：无账号，X-No-* 标记。
func oauthHeaders() http.Header {
	h := http.Header{}
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-cache")
	h.Set("Pragma", "no-cache")
	h.Set("X-Requested-With", "XMLHttpRequest")
	h.Set("X-Domain", "www.codebuddy.ai") // 固定值，中国端点同样适用
	h.Set("X-No-Authorization", "true")
	h.Set("X-No-User-Id", "true")
	h.Set("X-No-Enterprise-Id", "true")
	h.Set("X-No-Department-Info", "true")
	h.Set("User-Agent", userAgent())
	h.Set("X-Product", "SaaS")
	h.Set("X-Request-ID", uuidHex())
	h.Set("X-B3-TraceId", uuidHex())
	h.Set("X-B3-SpanId", randHex(8))
	h.Set("X-B3-Sampled", "1")
	return h
}

// configHeaders /v3/config 用 VSCode 指纹。
func configHeaders(t *auth.Token) http.Header {
	h := http.Header{}
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("X-Requested-With", "XMLHttpRequest")
	h.Set("Authorization", "Bearer "+t.AccessToken)
	h.Set("X-User-Id", t.UID)
	h.Set("X-Domain", t.Domain)
	h.Set("X-Product", "SaaS")
	h.Set("X-IDE-Type", "VSCode")
	h.Set("X-IDE-Name", "VSCode")
	h.Set("X-IDE-Version", "1.119.0")
	h.Set("X-Product-Version", "4.9.29177644")
	h.Set("X-Request-Trace-Id", uuidStd())
	h.Set("X-Env-ID", "production")
	h.Set("User-Agent", "VSCode/1.119.0 CodeBuddy/4.9.29177644")
	return h
}
