//文件路径 ./eleMain/aes_gcm.ts


import * as nodeCrypto from 'crypto';

/**
 * 与Go的 NormalizeAESKey 完全一致：对密钥做SHA256
 */
function normalizeKey(key: Buffer | Uint8Array | string): Buffer {
    if (typeof key === 'string') key = Buffer.from(key, 'utf8');

    // TS 下统一转 Buffer
    if (!(key instanceof Buffer)) {
        key = Buffer.from(key);
    }

    return nodeCrypto.createHash('sha256').update(key).digest();
}

/**
 * AES-GCM 加密
 * Go格式: [密文+16字节AuthTag] + [12字节Nonce]  (Nonce在末尾)
 */

/**
 * AES-GCM 加密函数
 * @param {Buffer|Uint8Array|string} plaintext 明文
 * @param {Buffer|Uint8Array|string} key 密钥（长度必须为 16 / 24 / 32 字节）
 * @returns {Buffer} 返回的 Buffer 格式： [12字节nonce][密文][16字节authTag]
 */
function aesEncryptGCM(
    plaintext: Buffer | Uint8Array | string,
    key: Buffer | Uint8Array | string
): Buffer | null {
    try {

        if (typeof plaintext === 'string') {
            plaintext = Buffer.from(plaintext, 'utf8');
        }

        // TS 下统一 Buffer
        if (!(plaintext instanceof Buffer)) {
            plaintext = Buffer.from(plaintext);
        }

        const normalizedKey: Buffer = normalizeKey(key);


        const nonce: Buffer = nodeCrypto.randomBytes(12)

        const cipher = nodeCrypto.createCipheriv(
            'aes-256-gcm',
            normalizedKey,
            nonce
        );

        const ciphertext: Buffer = Buffer.concat([
            cipher.update(plaintext),
            cipher.final()
        ]);

        const authTag: Buffer = cipher.getAuthTag();

        return Buffer.concat([
            nonce,
            ciphertext,
            authTag
        ]);

    } catch (err: any) {

        console.error("AES 加密失败:", err.message);

        return null;
    }
}

/**
 * AES-GCM 解密函数
 * @param {Buffer|Uint8Array} data 输入的加密数据（格式：[nonce][ciphertext][authTag]）
 * @param {Buffer|Uint8Array|string} key 密钥（长度必须为 16 / 24 / 32 字节）
 * @returns {Buffer} 返回解密后的明文字节（Buffer）
 */
function aesDecryptGCM(
    data: Buffer | Uint8Array,
    key: Buffer | Uint8Array | string
): Buffer {

    const normalizedKey: Buffer = normalizeKey(key);

    // TS 下统一 Buffer
    if (!(data instanceof Buffer)) {
        data = Buffer.from(data);
    }

    const nonce: Buffer = Buffer.from(data.slice(0, 12));

    const authTag: Buffer = Buffer.from(
        data.slice(data.length - 16)
    );

    const ciphertext: Buffer = Buffer.from(
        data.slice(
            12,
            data.length - 16
        )
    );

    const decipher = nodeCrypto.createDecipheriv(
        'aes-256-gcm',
        normalizedKey,
        nonce
    );

    decipher.setAuthTag(authTag);

    return Buffer.concat([
        decipher.update(ciphertext),
        decipher.final()
    ]);
}

// 关键：让 TS 识别这是 module，避免全局变量重复声明
export {
    aesEncryptGCM,
    aesDecryptGCM
};

// 如果你原项目仍然使用 require 导入，则保留
/*
module.exports = {
    aesEncryptGCM,
    aesDecryptGCM
};*/
