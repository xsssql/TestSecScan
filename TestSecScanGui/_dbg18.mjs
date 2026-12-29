// 量化一下：原报文以换行结尾时，用户增减末尾换行是否能改到字节？
// 'A\r\nB\r\n' -> view 'A\r\nB\r\n' -> vl len 3 (最后一项为 {"", ""})
// edit 'A\nB\n'  -> lines ['A','B','']  n=3 p=3 -> changed=[]
// edit 'A\nB'    -> lines ['A','B']     n=2 p=2 -> changed=[]
// edit 'A\nB\n\n'-> lines ['A','B','',''] n=4 p=3(s=0) -> changed=[3] 但 seps[2] 走了 keep
// ⇒ 末尾换行永远改不动（删不掉、加不上去）
