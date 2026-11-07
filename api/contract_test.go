package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	onebot "github.com/zjutjh/onebot-sdk"
	"github.com/zjutjh/onebot-sdk/api"
	"github.com/zjutjh/onebot-sdk/message"
)

func TestGetMsgWireContract(t *testing.T) {
	for _, body := range []string{`[{"type":"forward","data":{"id":"res"}}]`, `"[CQ:at,qq=3]原文"`} {
		t.Run(body, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var params map[string]any
				if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
					t.Error(err)
				}
				if r.URL.Path != "/get_msg" || params["message_id"] != float64(-42) {
					t.Errorf("请求错误: %s %+v", r.URL.Path, params)
				}
				fmt.Fprintf(w, `{"status":"ok","retcode":0,"data":{"message_id":-42,"group_id":"30","user_id":"40","message":%s}}`, body)
			}))
			defer server.Close()
			client := onebot.NewHTTPClient(server.URL)
			res, err := client.API().GetMsg(context.Background(), api.GetMsgRequest{MessageID: message.ID(-42)})
			if err != nil {
				t.Fatal(err)
			}
			if res.MessageID != -42 || res.GroupID != 30 || res.UserID != 40 || len(res.Message) != 1 || calls.Load() != 1 {
				t.Fatalf("消息读取错误或意外补拉: %+v，调用 %d 次", res, calls.Load())
			}
			if body[0] == '"' && res.Message.Text() != "[CQ:at,qq=3]原文" {
				t.Fatal("CQ 字符串被改写")
			}
		})
	}
	encoded, err := json.Marshal(api.DeleteEssenceMsgRequest{})
	if err != nil || string(encoded) != "{}" {
		t.Fatalf("可选零 ID 应省略: %s %v", encoded, err)
	}
	var nullable api.GetQzoneCommentListResponseCommentsItem
	if err := json.Unmarshal([]byte(`{"user_id":null}`), &nullable); err != nil || nullable.UserID != nil {
		t.Fatalf("nullable QZone ID 被改成数值定位符: %v", err)
	}
}

func TestQzoneObjectRoundTrip(t *testing.T) {
	const feedJSON = `{"cell_common":{"union_id":{"uf_key":"opaque","ext_ids":[{"future":"keep"}]}},"extra":[false,{"unknown":7}]}`
	const richJSON = `[{"type":"text","text":"正文","extra":{"keep":true}}]`
	var feed map[string]any
	if err := json.Unmarshal([]byte(feedJSON), &feed); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var params map[string]any
		if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/get_qzone_public_feeds":
			if params["cursor"] != "opaque-cursor" {
				t.Errorf("游标被改写: %+v", params)
			}
			fmt.Fprintf(w, `{"status":"ok","retcode":0,"data":{"feeds":[%s],"has_more":true,"next_cursor":"next"}}`, feedJSON)
		case "/comment_qzone_public_feed":
			var rich any
			_ = json.Unmarshal([]byte(richJSON), &rich)
			if !reflect.DeepEqual(params["feed"], feed) || !reflect.DeepEqual(params["content"], rich) {
				t.Errorf("富文本或完整对象丢失: %+v", params)
			}
			fmt.Fprint(w, `{"status":"ok","retcode":0,"data":{"future":{"keep":true}}}`)
		case "/set_qzone_public_like":
			if params["enable"] != false || !reflect.DeepEqual(params["feed"], feed) {
				t.Errorf("显式 false 或对象丢失: %+v", params)
			}
			fmt.Fprint(w, `{"status":"ok","retcode":0,"data":{}}`)
		default:
			t.Errorf("意外调用 %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := onebot.NewHTTPClient(server.URL).API()
	cursor := "opaque-cursor"
	page, err := client.GetQzonePublicFeeds(context.Background(), api.GetQzonePublicFeedsRequest{Cursor: &cursor})
	if err != nil || len(page.Feeds) != 1 || !reflect.DeepEqual(page.Feeds[0], feed) || page.NextCursor == nil || *page.NextCursor != "next" || !page.HasMore {
		t.Fatalf("分页响应错误: %+v %v", page, err)
	}
	comment, err := client.CommentQzonePublicFeed(context.Background(), api.CommentQzonePublicFeedRequest{
		Feed: page.Feeds[0], Content: api.CommentQzonePublicFeedRequestContentUnion{Raw: json.RawMessage(richJSON)},
	})
	if err != nil || comment.AdditionalProperties["future"] == nil {
		t.Fatalf("响应额外字段丢失: %+v %v", comment, err)
	}
	_, err = client.SetQzonePublicLike(context.Background(), api.SetQzonePublicLikeRequest{
		Feed: feed, Enable: &api.SetQzonePublicLikeRequestEnableUnion{Raw: json.RawMessage(`false`)},
	})
	if err != nil || calls.Load() != 3 {
		t.Fatalf("QZone 请求错误: %v，调用 %d 次", err, calls.Load())
	}
}
