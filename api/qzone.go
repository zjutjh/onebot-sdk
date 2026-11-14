package api

import (
	"bytes"
	"context"
	"fmt"

	"github.com/bytedance/sonic"
	"github.com/zjutjh/onebot-sdk/message"
)

// QzoneObject 保留空间动态、评论和回执的全部字段，未知数值不经 float64 中转
type QzoneObject map[string]any

// UnmarshalJSON 在保留原始结构的同时精确解码不透明数值
func (o *QzoneObject) UnmarshalJSON(data []byte) error {
	var value map[string]any
	decoder := sonic.ConfigStd.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	if value == nil {
		return fmt.Errorf("QQ 空间响应需要 JSON 对象")
	}
	*o = value
	return nil
}

// GetQzoneHomeFeedsRequest 指定空间主页和不透明续页游标，零 QQ 表示当前账号
type GetQzoneHomeFeedsRequest struct {
	TargetUin message.ID `json:"target_uin,omitempty"`
	Cursor    string     `json:"cursor,omitempty"`
}

// GetQzoneFeedDetailRequest 使用真实说说 tid 读取完整动态
type GetQzoneFeedDetailRequest struct {
	Tid string `json:"tid"`
}

// GetQzoneHomeFeeds 读取完整主页动态，保留上游分页和未知字段
func (c *Client) GetQzoneHomeFeeds(ctx context.Context, req GetQzoneHomeFeedsRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, "get_qzone_home_feeds", req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetQzoneFeedDetail 读取完整说说动态及评论游标，tid 须为 24 位十六进制编号
func (c *Client) GetQzoneFeedDetail(ctx context.Context, req GetQzoneFeedDetailRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, "get_qzone_feed_detail", req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetQzoneFeedComments 按完整动态和游标读取评论，原样保留后续互动需要的对象
func (c *Client) GetQzoneFeedComments(ctx context.Context, req GetQzonePublicCommentsRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, string(ActionGetQzonePublicComments), req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetQzoneFeedReplies 按完整动态、父评论和游标读取楼中楼
func (c *Client) GetQzoneFeedReplies(ctx context.Context, req GetQzonePublicRepliesRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, string(ActionGetQzonePublicReplies), req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SetQzoneFeedLike 使用完整动态中的定位信息设置普通赞
func (c *Client) SetQzoneFeedLike(ctx context.Context, req SetQzonePublicLikeRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, string(ActionSetQzonePublicLike), req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CommentQzoneFeed 评论完整动态，回执保留新评论及上游附加字段
func (c *Client) CommentQzoneFeed(ctx context.Context, req CommentQzonePublicFeedRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, string(ActionCommentQzonePublicFeed), req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ReplyQzoneFeed 回复完整动态中的评论或回复，回执原样保留
func (c *Client) ReplyQzoneFeed(ctx context.Context, req ReplyQzonePublicFeedRequest) (QzoneObject, error) {
	var out QzoneObject
	if err := c.caller.Call(ctx, string(ActionReplyQzonePublicFeed), req, &out); err != nil {
		return nil, err
	}
	return out, nil
}
