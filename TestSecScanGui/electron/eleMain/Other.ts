// 文件路径 ./eleMain/Other.ts
import * as nodeCrypto from 'crypto'

// 其他常用功能函数，如生成随机数
module.exports = {
    randomString,
};

/**
 * 生成随机字符串
 * @param {number} length - 要生成的字符长度
 * @param {number} type - 类型：
 *   0=小写，1=大写，2=数字，3=特殊符号，
 *   4=大小写，5=大小写数字，6=大小写数字符号
 * @returns {string} 随机字符串
 */
function randomString(length: number, type: number = 5): string {
    let chars: string = '';

    switch (type) {
        case 0:
            chars = 'abcdefghijklmnopqrstuvwxyz';
            break;
        case 1:
            chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ';
            break;
        case 2:
            chars = '0123456789';
            break;
        case 3:
            chars = '!@#$%^&*()-_=+[]{};:,.<>/?';
            break;
        case 4:
            chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ';
            break;
        case 5:
            chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789';
            break;
        case 6:
            chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()-_=+[]{};:,.<>/?';
            break;
        default:
            chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789';
    }

    let result: string = '';
    const bytes: Buffer = nodeCrypto.randomBytes(length);
    for (let i: number = 0; i < length; i++) {
        result += chars[bytes[i] % chars.length];
    }
    return result;
}