package scanFun

import (
	conf "github.com/TestSecScanClient/confType"
	"time"
)

var (
	ClientCmdQueue chan conf.ClientTask // 用于存放常规控制/更新指令
)

// InitClientWorker 初始化TCP工作线程池
func InitClientWorker() {
	ClientCmdQueue = make(chan conf.ClientTask, 2000)

	// 启动控制命令处理常驻线程（3个足够）
	for i := 0; i < 10; i++ {
		go ClientCmdWorker()
	}

}

func ClientCmdWorker() {
	defer func() {
		if r := recover(); r != nil {
			//ClientCmdWorker 异常崩溃，正在自我复活:%v
			_ = conf.LogError(conf.LogOption{TargetUUID: "", LangKey: "scan.ClientCmdWorker-01"}, "", r)
			time.Sleep(time.Second * 5)
			go ClientCmdWorker()
		}
	}()
	// 从全局实例或闭包中调用你的 ReceivedData，由于不知道你的实例变量名，这里假设可以通过包裹调用
	// 如果 TcpServerReceivedData 不需要特定的全局状态，可以直接像下面这样解包消费
	for task := range ClientCmdQueue {
		// 注意：需要将原来的异步接收函数改为同步消费，这里直接调用具体业务
		// 假设你的实体可以通过某种方式传入，或者该方法不需要 receiver
		// TCP数据业务处理回调
		conf.Call.TcpServerReceivedData(task.Conn, task.Data)
	}
}
