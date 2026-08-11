package handler

import "log"

// 全局信号量 — 限制并发 goroutine 数量，防止高 QPS 下 goroutine 泛滥导致内存耗尽
// 容量 500：按 25K QPS × 60ms 平均 goroutine 生命周期 = ~1500 稳态，但大部分 goroutine 执行极快（<1ms），
// 500 并发足以处理峰值。队列满时丢弃非关键异步任务（降级），保护主链路。
var asyncSem = make(chan struct{}, 500)

// asyncDropped 统计被丢弃的异步任务数
var asyncDropped int64

// goAsync 在信号量保护下启动 goroutine
// 如果信号量已满（所有 500 个槽位被占用），则丢弃任务并记录日志
func goAsync(fn func()) {
	select {
	case asyncSem <- struct{}{}:
		go func() {
			defer func() { <-asyncSem }()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[async] panic recovered: %v", r)
				}
			}()
			fn()
		}()
	default:
		asyncDropped++
		if asyncDropped%100 == 1 {
			log.Printf("[async] semaphore full, dropped task (total dropped: %d)", asyncDropped)
		}
	}
}

// AsyncDropped 返回累计被丢弃的异步任务数
func AsyncDropped() int64 {
	return asyncDropped
}

// AsyncActive 返回当前活跃的异步 goroutine 数
func AsyncActive() int {
	return len(asyncSem)
}

// AsyncCapacity 返回信号量总容量
func AsyncCapacity() int {
	return cap(asyncSem)
}
