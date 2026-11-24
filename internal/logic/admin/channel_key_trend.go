// 渠道按 Key 的趋势：从用量日志聚合，回答「哪个分组 Key 在恶化」。
//
// 为什么不复用 chn_health_snapshots：那张表只有 (channel_id, snapshot_at) 两维，
// 没有 Key/模型维度，新增维度也只能从改造之后开始积累。用量日志已经有 channel_key_id
// （000031 加的），直接聚合即可回看历史，且与「实际用了哪个 Key」是同一份事实。
package admin

import (
	"context"
	"math"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/common"
)

// keyTrendBucket 按查询时长选聚合粒度：太细会把 168h 切成上千个点，太粗看不出抖动
func keyTrendBucket(hours int) time.Duration {
	switch {
	case hours <= 3:
		return 5 * time.Minute
	case hours <= 12:
		return 15 * time.Minute
	case hours <= 48:
		return 30 * time.Minute
	default:
		return time.Hour
	}
}

type keyTrendRow struct {
	ChannelKeyId int64   `json:"channel_key_id"`
	BucketAt     string  `json:"bucket_at"`
	Requests     int64   `json:"requests"`
	Success      int64   `json:"success"`
	LatencyMs    float64 `json:"latency_ms"`
}

// GetChannelKeyTrend 按 Key 聚合请求量 / 成功率 / 延迟
func (s *sAdmin) GetChannelKeyTrend(ctx context.Context, req *v1.ChannelKeyTrendReq) (*v1.ChannelKeyTrendRes, error) {
	if n, err := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Count(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, common.NewBusinessError(404, "渠道不存在")
	}

	bucket := keyTrendBucket(req.Hours)
	since := time.Now().Add(-time.Duration(req.Hours) * time.Hour)

	// date_bin 把时间对齐到固定间隔（PG 14+）；比 floor(epoch/n)*n 更稳。
	// 间隔用 make_interval(secs => n) 传秒数：Go 的 "15m0s" 不是合法 PG interval 字面量。
	rows, err := g.DB().GetAll(ctx, `
		SELECT channel_key_id,
		       to_char(date_bin(make_interval(secs => $1), created_at, timestamp 'epoch'), 'YYYY-MM-DD"T"HH24:MI:SS') AS bucket_at,
		       count(*) AS requests,
		       count(*) FILTER (WHERE status = 'success') AS success,
		       COALESCE(avg(latency_ms) FILTER (WHERE status = 'success'), 0) AS latency_ms
		  FROM bil_usage_logs
		 WHERE channel_id = $2 AND created_at >= $3
		 GROUP BY 1, 2
		 ORDER BY 2 ASC, 1 ASC`,
		int(bucket.Seconds()), req.ID, since)
	if err != nil {
		return nil, err
	}

	// Key 名称：一次查全，避免每个 Key 一次
	nameRows, err := dao.ChnChannelKeys.Ctx(ctx).
		Where("channel_id", req.ID).
		Fields("id, name").
		All()
	if err != nil {
		return nil, err
	}
	keyNames := make(map[int64]string, len(nameRows))
	for _, r := range nameRows {
		keyNames[r["id"].Int64()] = r["name"].String()
	}

	// 保持 Key 首次出现的顺序不稳，改为按 key_id 升序输出（前端再按总量排序）
	order := []int64{}
	byKey := map[int64]*v1.KeyTrendSeries{}
	for _, r := range rows {
		var row keyTrendRow
		if err = r.Struct(&row); err != nil {
			return nil, err
		}
		series, ok := byKey[row.ChannelKeyId]
		if !ok {
			name := keyNames[row.ChannelKeyId]
			if name == "" {
				if row.ChannelKeyId == 0 {
					name = "未归因"
				} else {
					name = "已删除的 Key"
				}
			}
			series = &v1.KeyTrendSeries{KeyID: row.ChannelKeyId, KeyName: name, Points: []v1.KeyTrendPoint{}}
			byKey[row.ChannelKeyId] = series
			order = append(order, row.ChannelKeyId)
		}
		series.Total += row.Requests
		series.Success += row.Success
		rate := 0.0
		if row.Requests > 0 {
			rate = math.Round(float64(row.Success)/float64(row.Requests)*10000) / 100
		}
		series.Points = append(series.Points, v1.KeyTrendPoint{
			BucketAt:    row.BucketAt,
			Requests:    row.Requests,
			SuccessRate: rate,
			LatencyMs:   int64(math.Round(row.LatencyMs)),
		})
	}

	res := &v1.ChannelKeyTrendRes{
		BucketMinutes: int(bucket.Minutes()),
		Series:        make([]v1.KeyTrendSeries, 0, len(order)),
	}
	for _, id := range order {
		res.Series = append(res.Series, *byKey[id])
	}
	return res, nil
}
