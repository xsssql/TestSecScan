/**
 * 文件路径 ./eleMain/YamlPoc.ts
 * Electron main process — YAML config + binary file read/write utilities
 */
const fs = require('fs')
const path = require('path')
const YAML = require('yaml')

// ---------------------------------------------------------------------------
// File read / write
// ---------------------------------------------------------------------------

/**
 * Read file as Buffer
 */
function readFile(filePath: string): Buffer {
    return fs.readFileSync(filePath)
}

/**
 * Write Buffer / Uint8Array / string to file
 */
function writeFile(filePath: string, data: any): void {
    fs.mkdirSync(path.dirname(filePath), { recursive: true })
    fs.writeFileSync(filePath, data)
}

// ---------------------------------------------------------------------------
// YAML read / save
// ---------------------------------------------------------------------------

/**
 * YAML file → object
 */
function yamlPocRead(filePath: string): any {
    const raw = fs.readFileSync(filePath, 'utf8')
    return YAML.parse(raw)
}

/**
 * Object → YAML file (preserve comments)
 */
function yamlPocSave(
    filePath: string,
    data: any,
    defaultComments = {}
): void {

    // 1. Build YAML document
    const doc = YAML.parseDocument(YAML.stringify(data))

    // 2. Apply default comments
    _applyCommentsRecursive(doc.contents, '', defaultComments)

    // 3. Merge old comments
    if (fs.existsSync(filePath)) {
        try {
            const oldRaw = fs.readFileSync(filePath, 'utf8')
            const oldDoc = YAML.parseDocument(oldRaw)

            _overrideComments(oldDoc.contents, doc.contents)

        } catch (e: any) {
            console.warn('yaml merge comment error:', e.message)
        }
    }

    // 4. Write file
    const output = doc.toString({ indent: 2 })

    fs.mkdirSync(path.dirname(filePath), {
        recursive: true
    })

    fs.writeFileSync(filePath, output, 'utf8')
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

function _applyCommentsRecursive(
    node: any,
    parentPath: string,
    comments: any
) {

    if (!node || !node.items) {
        return
    }

    for (const pair of node.items) {

        if (!YAML.isPair(pair)) {
            continue
        }

        const keyStr = String(
            pair.key?.value ?? pair.key
        )

        const dotPath = parentPath
            ? `${parentPath}.${keyStr}`
            : keyStr

        if (comments[dotPath]) {

            const comment = _normaliseComment(
                comments[dotPath]
            )

            const keyNode = pair.key

            if (comment && !keyNode.commentBefore) {
                keyNode.commentBefore = comment
            }
        }

        if (pair.value && pair.value.items) {
            _applyCommentsRecursive(
                pair.value,
                dotPath,
                comments
            )
        }
    }
}

function _overrideComments(
    oldNode: any,
    newNode: any
) {

    if (
        !oldNode ||
        !oldNode.items ||
        !newNode ||
        !newNode.items
    ) {
        return
    }

    const oldPairs = new Map<string, any>()

    for (const pair of oldNode.items) {

        if (!YAML.isPair(pair)) {
            continue
        }

        const k = String(
            pair.key?.value ?? pair.key
        )

        oldPairs.set(k, pair)
    }

    for (const newPair of newNode.items) {

        if (!YAML.isPair(newPair)) {
            continue
        }

        const k = String(
            newPair.key?.value ?? newPair.key
        )

        const oldPair = oldPairs.get(k)

        if (!oldPair) {
            continue
        }

        const oldKey = oldPair.key
        const newKey = newPair.key

        if (oldKey.commentBefore) {
            newKey.commentBefore = oldKey.commentBefore
        }

        if (oldKey.comment) {
            newKey.comment = oldKey.comment
        }

        if (
            oldPair.value &&
            oldPair.value.items &&
            newPair.value &&
            newPair.value.items
        ) {
            _overrideComments(
                oldPair.value,
                newPair.value
            )
        }
    }
}

function _normaliseComment(text: string): string {

    text = text.trim()

    if (!text) {
        return ''
    }

    return text.startsWith('#')
        ? text.slice(1).trimStart()
        : text
}

// ---------------------------------------------------------------------------
// exports
// ---------------------------------------------------------------------------

module.exports = {
    readFile,
    writeFile,
    yamlPocRead,
    yamlPocSave
}