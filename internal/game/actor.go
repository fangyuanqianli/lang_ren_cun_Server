package game

import (
	"context"
	"time"
)

// Room actor 机制：每个房间的全部状态由单个 goroutine（Room.run）串行读写，
// 业务以闭包形式投递到 Room.queue。这是 Go 服务端处理共享可变状态的地道做法
// （"Share memory by communicating"），取代旧版的全局互斥锁。

const roomQueueBuffer = 256

// run 房间主循环：依次执行队列里的业务闭包。
// leaveRoom 发现房间为空会调用 destroy，本轮闭包结束后退出 goroutine。
// queue 永不关闭（避免与在途投递竞争 send-on-closed），进程退出时随 runtime 回收。
func (r *Room) run() {
	for f := range r.queue {
		f()
		if r.destroyed {
			return
		}
	}
}

// act 异步投递一个业务闭包（不需要回执的请求用它，如移动广播）。
// 房间已销毁返回 false。
func (r *Room) act(f func()) bool {
	select {
	case r.queue <- f:
		return true
	case <-r.ctx.Done():
		return false
	}
}

// actWait 同步投递：闭包在房间 goroutine 里执行完毕才返回（需要回执的请求用它）。
// 锁纪律：调用方不得持有 Manager.mu 阻塞在本方法上——闭包内可能短暂获取 Manager.mu。
func (r *Room) actWait(f func()) bool {
	done := make(chan struct{})
	if !r.act(func() {
		defer close(done)
		f()
	}) {
		return false
	}
	<-done
	return true
}

// delay 房间延迟任务：d 后把 fn 投递进队列；期间房间销毁则放弃。
// 取代旧版 "goroutine + time.Sleep + 状态轮询" 的倒计时写法。
func (r *Room) delay(d time.Duration, fn func()) {
	go func() {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
			r.act(fn)
		case <-r.ctx.Done():
		}
	}()
}

// waitTimer 睡 d 秒或等 ctx 取消，二者先到为准。返回 false 表示 ctx 已取消。
func waitTimer(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// destroy 标记房间销毁并取消生命周期 ctx（连带取消 gameCtx/全部 delay）。
// 只能在房间 actor 闭包内调用（destroyed 仅 actor 读写）。
func (r *Room) destroy() {
	r.destroyed = true
	r.cancel()
}
