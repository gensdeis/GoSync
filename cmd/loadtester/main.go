package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	// 커맨드 라인 인자 파싱
	url := flag.String("url", "http://localhost:8080/api/v1/jobs", "Target URL")
	total := flag.Int("n", 1000, "총 요청 수")
	concurrency := flag.Int("c", 50, "동시 실행 고루틴 수")
	flag.Parse()

	fmt.Printf("=== 부하 테스트 시작 ===\n")
	fmt.Printf("대상 URL: %s\n", *url)
	fmt.Printf("요청 수: %d, 동시성: %d\n", *total, *concurrency)

	var successCount int64
	var failCount int64

	start := time.Now()
	var wg sync.WaitGroup
	jobs := make(chan int, *total)

	// 워커 풀 시작
	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				if sendRequest(*url) {
					atomic.AddInt64(&successCount, 1)
				} else {
					atomic.AddInt64(&failCount, 1)
				}
				
				// 진행 상황 출력
				current := atomic.LoadInt64(&successCount) + atomic.LoadInt64(&failCount)
				if current%int64(*total/20) == 0 { // 5% 마다
					fmt.Printf("진행 중: %d/%d (%.1f%%)\n", current, *total, float64(current)/float64(*total)*100)
				}
			}
		}()
	}

	// 작업 큐에 요청 추가
	for i := 0; i < *total; i++ {
		jobs <- i
	}
	close(jobs)

	// 모든 워커 완료 대기
	wg.Wait()
	duration := time.Since(start)

	// 결과 출력
	printResults(*total, successCount, failCount, duration)
}

var httpClient *http.Client

func init() {
	// HTTP 클라이언트 최적화 (Connection Pooling)
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 1000
	t.MaxIdleConnsPerHost = 1000
	t.MaxConnsPerHost = 1000
	t.IdleConnTimeout = 90 * time.Second

	httpClient = &http.Client{
		Transport: t,
		Timeout:   10 * time.Second,
	}
}

func sendRequest(url string) bool {
	// JSON 페이로드 생성
	jsonBody := []byte(`{"payload": {"type": "loadtest", "data": {"key": "stress-test"}}}`)
	
	// HTTP POST 요청 전송 (최적화된 클라이언트 사용)
	resp, err := httpClient.Post(url, "application/json", bytes.NewBuffer(jsonBody))
	if err != nil {
		// 에러 발생 시 출력 (디버깅용)
		// fmt.Printf("Req failed: %v\n", err)
		return false
	}
	// Body를 꼭 읽고 닫아야 연결이 재사용됨
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	// 201 Created 확인
	return resp.StatusCode == http.StatusCreated
}

func printResults(total int, success, failed int64, duration time.Duration) {
	rps := float64(total) / duration.Seconds()

	fmt.Printf("\n=== 테스트 결과 ===\n")
	fmt.Printf("총 소요 시간: %v\n", duration)
	fmt.Printf("성공: %d (%.2f%%)\n", success, float64(success)/float64(total)*100)
	fmt.Printf("실패: %d (%.2f%%)\n", failed, float64(failed)/float64(total)*100)
	fmt.Printf("RPS (초당 요청 수): %.2f\n", rps)
	fmt.Printf("===================\n")
}
