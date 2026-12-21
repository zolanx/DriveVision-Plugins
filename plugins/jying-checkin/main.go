package main

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unsafe"
)

var allocations = map[uint32][]byte{}

//go:wasmexport dv_alloc
func dvAlloc(size uint32) uint32 {
	if size == 0 {
		size = 1
	}
	buffer := make([]byte, size)
	ptr := uint32(uintptr(unsafe.Pointer(&buffer[0])))
	allocations[ptr] = buffer
	return ptr
}

//go:wasmexport dv_free
func dvFree(ptr uint32) {
	delete(allocations, ptr)
}

//go:wasmexport dv_ping
func dvPing() int32 { return 1 }

//go:wasmimport env dv_host_call
func dvHostCall(ptr, size uint32) uint64

type hostResponse struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type checkinRecord struct {
	Date          string `json:"date"`
	OK            bool   `json:"ok"`
	Message       string `json:"message"`
	PointsAwarded int    `json:"pointsAwarded"`
	TotalDays     int    `json:"totalDays"`
}

type checkinStats struct {
	CheckedToday bool   `json:"checked_today"`
	Today        string `json:"today"`
	MyTotalDays  int    `json:"my_total_days"`
	RewardPoints int    `json:"reward_points"`
}

type checkinDoResponse struct {
	Status        string `json:"status"`
	Message       string `json:"message"`
	PointsAwarded int    `json:"points_awarded"`
	CheckedToday  bool   `json:"checked_today"`
	MyTotalDays   int    `json:"my_total_days"`
	Today         string `json:"today"`
}

func readMemory(ptr, size uint32) []byte {
	if size == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(uintptr(ptr))), int(size))
}

func writeMemory(body []byte) uint64 {
	ptr := dvAlloc(uint32(len(body)))
	copy(readMemory(ptr, uint32(len(body))), body)
	return uint64(ptr)<<32 | uint64(len(body))
}

func callHost(method string, params map[string]any) hostResponse {
	payload, _ := json.Marshal(map[string]any{"method": method, "params": params})
	ptr := dvAlloc(uint32(len(payload)))
	copy(readMemory(ptr, uint32(len(payload))), payload)
	packed := dvHostCall(ptr, uint32(len(payload)))
	response := hostResponse{}
	if packed == 0 {
		return response
	}
	_ = json.Unmarshal(readMemory(uint32(packed>>32), uint32(packed)), &response)
	return response
}

func hostJSON(method string, params map[string]any, target any) error {
	response := callHost(method, params)
	if !response.OK {
		return &hostError{Code: response.Error.Code, Message: response.Error.Message}
	}
	if target == nil {
		return nil
	}
	return json.Unmarshal(response.Result, target)
}

type hostError struct {
	Code    string
	Message string
}

func (e *hostError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

func apiKey() string {
	var secret struct {
		Value string `json:"value"`
	}
	if err := hostJSON("secrets.get", map[string]any{"key": "apiKey"}, &secret); err == nil && strings.TrimSpace(secret.Value) != "" {
		return strings.TrimSpace(secret.Value)
	}
	var config map[string]any
	if err := hostJSON("config.get", nil, &config); err == nil {
		if value, ok := config["apiKey"].(string); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func jyingRequest(method, path, key, body string) (int, []byte, error) {
	params := map[string]any{
		"method": method,
		"url":    "https://www.jying.top" + path,
		"headers": map[string]any{
			"X-API-Key":       key,
			"Accept":          "application/json",
			"Accept-Language": "zh-CN",
		},
		"timeoutMs": 15000,
		"maxBytes":  1 << 20,
	}
	if body != "" {
		params["body"] = body
	}
	var result struct {
		Status  int    `json:"status"`
		Headers any    `json:"headers"`
		Body    string `json:"body"`
	}
	if err := hostJSON("http.request", params, &result); err != nil {
		return 0, nil, err
	}
	return result.Status, []byte(result.Body), nil
}

func apiErrorMessage(status int, body []byte, fallback string) string {
	var payload struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	if json.Unmarshal(body, &payload) == nil && strings.TrimSpace(payload.Message) != "" {
		return payload.Message
	}
	if status > 0 {
		return fallback + "（HTTP " + itoa(status) + "）"
	}
	return fallback
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func today() string {
	location := time.FixedZone("Asia/Shanghai", 8*3600)
	return time.Now().In(location).Format("2006-01-02")
}

func recordResult(record checkinRecord) {
	_ = hostJSON("storage.set", map[string]any{
		"collection": "records", "key": record.Date, "value": record,
	}, nil)
}

func notify(date string, ok bool, message string) {
	severity := "info"
	title := "聚影自动签到成功"
	if !ok {
		severity = "error"
		title = "聚影自动签到失败"
	}
	_ = hostJSON("notifications.emit", map[string]any{
		"eventCode": "plugin.run_finished",
		"severity":  severity,
		"title":     title,
		"body":      message,
		"dedupeKey": "jying-checkin-" + date,
	}, nil)
}

func runCheckin() map[string]any {
	date := today()
	key := apiKey()
	if key == "" {
		record := checkinRecord{Date: date, OK: false, Message: "未配置聚影个人 API Key。"}
		recordResult(record)
		return map[string]any{"ok": false, "message": record.Message}
	}

	status, body, err := jyingRequest("GET", "/api/key/v1/checkin/stats/", key, "")
	if err != nil {
		record := checkinRecord{Date: date, OK: false, Message: "查询签到状态失败：" + err.Error()}
		recordResult(record)
		notify(date, false, record.Message)
		return map[string]any{"ok": false, "message": record.Message}
	}
	if status < 200 || status >= 300 {
		message := "查询签到状态失败：" + apiErrorMessage(status, body, "聚影接口返回错误")
		record := checkinRecord{Date: date, OK: false, Message: message}
		recordResult(record)
		notify(date, false, message)
		return map[string]any{"ok": false, "message": message}
	}
	var stats checkinStats
	if err := json.Unmarshal(body, &stats); err != nil {
		message := "解析聚影签到状态失败。"
		record := checkinRecord{Date: date, OK: false, Message: message}
		recordResult(record)
		return map[string]any{"ok": false, "message": message}
	}
	if stats.Today != "" {
		date = stats.Today
	}
	if stats.CheckedToday {
		message := "今日已签到，无需重复操作。"
		return map[string]any{"ok": true, "message": message, "skipped": true, "totalDays": stats.MyTotalDays}
	}

	status, body, err = jyingRequest("POST", "/api/key/v1/checkin/do/", key, "{}")
	if err != nil {
		record := checkinRecord{Date: date, OK: false, Message: "执行签到失败：" + err.Error()}
		recordResult(record)
		notify(date, false, record.Message)
		return map[string]any{"ok": false, "message": record.Message}
	}
	if status < 200 || status >= 300 {
		message := "执行签到失败：" + apiErrorMessage(status, body, "聚影接口返回错误")
		record := checkinRecord{Date: date, OK: false, Message: message}
		recordResult(record)
		notify(date, false, message)
		return map[string]any{"ok": false, "message": message}
	}
	var done checkinDoResponse
	if err := json.Unmarshal(body, &done); err != nil {
		message := "解析签到结果失败。"
		record := checkinRecord{Date: date, OK: false, Message: message}
		recordResult(record)
		return map[string]any{"ok": false, "message": message}
	}
	message := strings.TrimSpace(done.Message)
	if message == "" {
		message = "签到成功。"
	}
	if done.Today != "" {
		date = done.Today
	}
	record := checkinRecord{
		Date: date, OK: true, Message: message,
		PointsAwarded: done.PointsAwarded, TotalDays: done.MyTotalDays,
	}
	recordResult(record)
	notify(date, true, message)
	return map[string]any{
		"ok": true, "message": message,
		"pointsAwarded": done.PointsAwarded, "totalDays": done.MyTotalDays,
	}
}

func dataView() map[string]any {
	var listed struct {
		Items []struct {
			Key   string          `json:"key"`
			Value json.RawMessage `json:"value"`
		} `json:"items"`
	}
	_ = hostJSON("storage.list", map[string]any{"collection": "records", "limit": 90}, &listed)
	records := make([]checkinRecord, 0, len(listed.Items))
	for _, item := range listed.Items {
		var record checkinRecord
		if json.Unmarshal(item.Value, &record) == nil {
			if record.Date == "" {
				record.Date = item.Key
			}
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Date > records[j].Date })
	if len(records) > 14 {
		records = records[:14]
	}
	rows := make([]map[string]any, 0, len(records))
	for _, record := range records {
		result := "成功"
		if !record.OK {
			result = "失败"
		}
		rows = append(rows, map[string]any{
			"date": record.Date, "result": result, "points": record.PointsAwarded,
			"totalDays": record.TotalDays, "message": record.Message,
		})
	}
	return map[string]any{
		"title":   "聚影签到记录",
		"summary": []map[string]any{{"label": "记录数", "value": len(rows)}},
		"sections": []map[string]any{
			{"title": "最近 14 次", "rows": rows, "emptyText": "还没有签到记录。"},
		},
	}
}

//go:wasmexport dv_invoke
func dvInvoke(ptr, size uint32) uint64 {
	var input struct {
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	_ = json.Unmarshal(readMemory(ptr, size), &input)
	var result any
	switch input.Method {
	case "task.run", "checkin.run":
		result = runCheckin()
	case "plugin.dataView":
		result = dataView()
	default:
		result = map[string]any{"ok": false, "message": "不支持的方法：" + input.Method}
	}
	body, _ := json.Marshal(result)
	return writeMemory(body)
}

func main() {}
