// ============================================================================
// http.ts HTTP 工具模块（2026-09-03 新增）
// ============================================================================
// 职责：封装 axios，提供 httpGet / httpPost 统一方法
// 设计：基于 Promise，自动解析 JSON，自动附带错误处理
// ============================================================================

import axios, { AxiosRequestConfig, AxiosResponse } from 'axios'

const httpInstance = axios.create({
    baseURL: '/',
    timeout: 30000,
    headers: {
        'Content-Type': 'application/json',
    },
})

// 响应拦截器
httpInstance.interceptors.response.use(
    (response: AxiosResponse) => response.data,
    (error: any) => {
        console.error('[http] request error:', error?.message || error)
        return Promise.reject(error)
    }
)

/**
 * GET 请求
 * @param url 请求地址
 * @param params 查询参数
 * @param config 额外配置
 */
export function httpGet<T = any>(
    url: string,
    params?: Record<string, any>,
    config?: AxiosRequestConfig
): Promise<T> {
    return httpInstance.get(url, { params, ...config }) as unknown as Promise<T>
}

/**
 * POST 请求
 * @param url 请求地址
 * @param data 请求体
 * @param config 额外配置
 */
export function httpPost<T = any>(
    url: string,
    data?: any,
    config?: AxiosRequestConfig
): Promise<T> {
    return httpInstance.post(url, data, config) as unknown as Promise<T>
}

export default {
    httpGet,
    httpPost,
}
