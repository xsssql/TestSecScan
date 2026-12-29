'use strict';

/**
 * TestSec 维护的 inflight 等价实现（drop-in replacement）。
 *
 * 背景：上游 `inflight@1.0.6` 已停止维护（npm 标记 deprecated），扫描器报告
 * QAXOSS-2023-037041 且无可用修复版本；其唯一使用方是 `glob@7`（electron-builder
 * 打包工具链内部）。这里用不依赖 `once` / `wrappy` 的等价实现替换，语义与原版一致：
 *
 *   - 同一 key 的并发请求只执行一次真实操作，其余请求排队等第一次的结果；
 *   - 已登记过的 key 再次调用返回 null（调用方据此跳过重复发起）；
 *   - 返回的执行器只对外触发一次，内部在回调过程中新增的请求通过 nextTick 追加执行。
 */

var reqs = Object.create(null);

function inflight(key, cb) {
  if (reqs[key]) {
    reqs[key].push(cb);
    return null;
  }

  reqs[key] = [cb];
  return makeres(key);
}

function makeres(key) {
  var called = false;

  // 内部执行体：可以被 nextTick 重入（对应上游 once 包装内部的具名 RES）
  function RES() {
    var cbs = reqs[key];
    if (!cbs) {
      return;
    }

    var len = cbs.length;
    var args = slice(arguments);

    try {
      for (var i = 0; i < len; i++) {
        cbs[i].apply(null, args);
      }
    } finally {
      if (cbs.length > len) {
        // 回调执行期间又有人登记了同一 key：本轮只处理已登记的，剩余的下一轮再跑
        cbs.splice(0, len);
        process.nextTick(function () {
          RES.apply(null, args);
        });
      } else {
        delete reqs[key];
      }
    }
  }

  // 对外执行器：等价于上游的 once(RES)，重复调用直接忽略
  return function onceWrapper() {
    if (called === true) {
      return;
    }

    called = true;
    return RES.apply(null, arguments);
  };
}

function slice(args) {
  var length = args.length;
  var array = [];

  for (var i = 0; i < length; i++) {
    array[i] = args[i];
  }

  return array;
}

module.exports = inflight;
