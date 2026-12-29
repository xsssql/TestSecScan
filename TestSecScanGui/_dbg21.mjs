// lines ['A','B',''], changed [2], oneToOne false (n=3 m=2), crlf true
// seps computed: keep: p? 前缀匹配: p=2 (A,B 都匹配, p<n=3 且 p<m=2 → p 停在 2)
// keep[0]=0 keep[1]=1 keep[2]=-1
// seps[0] = vl[0].sep = '\r\n'
// seps[1] = vl[1].sep = ''   ← 原视图 B 行没有换行 (原字节 'A\r\nB')
// seps[2] = i=2 = n-1 → '' (末行不带换行)
// 结果: 'A\r\n' + 'B' + '' + '' = 'A\r\nB'  ← 用户加的换行丢了！
