package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	onebot "github.com/zjutjh/onebot-sdk"
	"github.com/zjutjh/onebot-sdk/api"
)

func TestQzoneRichActionsPreserveObjects(t *testing.T) {
	const object = `{"cell_common":{"union_id":{"feed_id":"1127000000f1536501000000","future_id":9223372036854775806},"cur_like_key":"like-key"},"future":{"value":9007199254740993,"nil":null,"flag":false}}`
	var feed api.QzoneObject
	if err := json.Unmarshal([]byte(object), &feed); err != nil {
		t.Fatal(err)
	}
	comment := api.QzoneObject{"id": "0", "user": map[string]any{"uin": "20002", "uid": "opaque-user"}, "reply_attach_info": "reply-next"}
	reply := api.QzoneObject{"id": "nested", "user": map[string]any{"uin": "30003"}}
	tests := []struct {
		name   string
		action string
		params string
		call   func(*api.Client) (api.QzoneObject, error)
	}{
		{"home", "get_qzone_home_feeds", `{"target_uin":20002,"cursor":"home-next"}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.GetQzoneHomeFeeds(context.Background(), api.GetQzoneHomeFeedsRequest{TargetUin: 20002, Cursor: "home-next"})
		}},
		{"self_home", "get_qzone_home_feeds", `{}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.GetQzoneHomeFeeds(context.Background(), api.GetQzoneHomeFeedsRequest{})
		}},
		{"detail", "get_qzone_feed_detail", `{"tid":"1127000000f1536501000000"}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.GetQzoneFeedDetail(context.Background(), api.GetQzoneFeedDetailRequest{Tid: "1127000000f1536501000000"})
		}},
		{"comments", "get_qzone_public_comments", `{"feed":` + object + `,"cursor":"comments-next"}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.GetQzoneFeedComments(context.Background(), api.GetQzonePublicCommentsRequest{Feed: feed, Cursor: "comments-next"})
		}},
		{"replies", "get_qzone_public_replies", `{"feed":` + object + `,"comment":{"id":"0","user":{"uin":"20002","uid":"opaque-user"},"reply_attach_info":"reply-next"},"cursor":"next","page_size":20}`, func(c *api.Client) (api.QzoneObject, error) {
			cursor := "next"
			return c.GetQzoneFeedReplies(context.Background(), api.GetQzonePublicRepliesRequest{Feed: feed, Comment: comment, Cursor: &cursor, PageSize: &api.GetQzonePublicRepliesRequestPageSizeUnion{Raw: json.RawMessage("20")}})
		}},
		{"like", "set_qzone_public_like", `{"feed":` + object + `,"enable":true}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.SetQzoneFeedLike(context.Background(), api.SetQzonePublicLikeRequest{Feed: feed, Enable: &api.SetQzonePublicLikeRequestEnableUnion{Raw: json.RawMessage("true")}})
		}},
		{"comment", "comment_qzone_public_feed", `{"feed":` + object + `,"content":"正文"}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.CommentQzoneFeed(context.Background(), api.CommentQzonePublicFeedRequest{Feed: feed, Content: api.CommentQzonePublicFeedRequestContentUnion{Raw: json.RawMessage(`"正文"`)}})
		}},
		{"reply", "reply_qzone_public_feed", `{"feed":` + object + `,"comment":{"id":"0","user":{"uin":"20002","uid":"opaque-user"},"reply_attach_info":"reply-next"},"reply":{"id":"nested","user":{"uin":"30003"}},"content":"回复"}`, func(c *api.Client) (api.QzoneObject, error) {
			return c.ReplyQzoneFeed(context.Background(), api.ReplyQzonePublicFeedRequest{Feed: feed, Comment: comment, Reply: reply, Content: api.ReplyQzonePublicFeedRequestContentUnion{Raw: json.RawMessage(`"回复"`)}})
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var got, want api.QzoneObject
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				if err := json.Unmarshal([]byte(test.params), &want); err != nil {
					t.Fatal(err)
				}
				if r.URL.Path != "/"+test.action || !reflect.DeepEqual(got, want) {
					t.Errorf("请求被改写: %s %+v，期望 %+v", r.URL.Path, got, want)
				}
				fmt.Fprintf(w, `{"status":"ok","retcode":0,"data":%s}`, object)
			}))
			defer server.Close()
			result, err := test.call(onebot.NewHTTPClient(server.URL).API())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result, feed) || calls.Load() != 1 {
				t.Fatalf("响应或调用次数错误: %+v，调用 %d 次", result, calls.Load())
			}
			encoded, err := json.Marshal(result)
			var roundTrip api.QzoneObject
			if err != nil || json.Unmarshal(encoded, &roundTrip) != nil || !reflect.DeepEqual(result, roundTrip) {
				t.Fatalf("完整动态往返丢失字段: %s %v", encoded, err)
			}
		})
	}
}

func TestQzoneRichErrorRemainsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"failed","retcode":1404,"wording":"unsupported","data":null}`)
	}))
	defer server.Close()
	result, err := onebot.NewHTTPClient(server.URL).API().GetQzoneFeedDetail(context.Background(), api.GetQzoneFeedDetailRequest{Tid: "1127000000f1536501000000"})
	var apiErr *onebot.APIError
	if result != nil || !errors.As(err, &apiErr) || apiErr.RetCode != 1404 {
		t.Fatalf("真实错误未保留: %+v %v", result, err)
	}
}

func TestQzoneObjectRequiresObject(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `"text"`} {
		var object api.QzoneObject
		if err := json.Unmarshal([]byte(raw), &object); err == nil {
			t.Errorf("不应接受非对象响应: %s", raw)
		}
	}
}
