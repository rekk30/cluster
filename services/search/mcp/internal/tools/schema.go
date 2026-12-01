package tools

// Input schemas are written as JSON Schema 2020-12 because the SDK validates
// arguments against them and applies the declared defaults. The structs below
// stay in sync with them; a test asserts every default lands in its struct.

const searchWebSchema = `{
  "type": "object",
  "properties": {
    "query": {"type": "string", "minLength": 1, "maxLength": 500},
    "limit": {"type": "integer", "minimum": 1, "maximum": 10, "default": 10}
  },
  "required": ["query"]
}`

const rerankDocumentsSchema = `{
  "type": "object",
  "properties": {
    "query": {"type": "string", "minLength": 1, "maxLength": 500},
    "documents": {
      "type": "array",
      "minItems": 1,
      "maxItems": 100,
      "items": {
        "type": "object",
        "properties": {
          "id": {"type": "string"},
          "title": {"type": "string"},
          "url": {"type": "string", "format": "uri"},
          "content": {"type": "string", "minLength": 1, "maxLength": 100000}
        },
        "required": ["content"]
      }
    },
    "limit": {"type": "integer", "minimum": 1, "maximum": 20, "default": 5}
  },
  "required": ["query", "documents"]
}`

const researchSourcesSchema = `{
  "type": "object",
  "properties": {
    "query": {"type": "string", "minLength": 1, "maxLength": 500},
    "urls": {
      "type": "array",
      "minItems": 1,
      "maxItems": 5,
      "items": {"type": "string", "format": "uri"}
    },
    "limit": {"type": "integer", "minimum": 1, "maximum": 12, "default": 8}
  },
  "required": ["query", "urls"]
}`

const researchDailySchema = `{
  "type": "object",
  "properties": {
    "query": {"type": "string", "minLength": 1, "maxLength": 500},
    "search_queries": {
      "type": "array",
      "maxItems": 3,
      "default": [],
      "items": {"type": "string", "minLength": 1, "maxLength": 500}
    },
    "preferred_domains": {
      "type": "array",
      "maxItems": 10,
      "default": [],
      "items": {"type": "string", "minLength": 1, "maxLength": 253}
    },
    "limit": {"type": "integer", "minimum": 1, "maximum": 8, "default": 6},
    "rerank_candidates": {"type": "integer", "minimum": 3, "maximum": 12, "default": 8}
  },
  "required": ["query"]
}`

const researchDeepSchema = `{
  "type": "object",
  "properties": {
    "query": {"type": "string", "minLength": 1, "maxLength": 500},
    "search_queries": {
      "type": "array",
      "maxItems": 11,
      "default": [],
      "items": {"type": "string", "minLength": 1, "maxLength": 500}
    },
    "preferred_domains": {
      "type": "array",
      "maxItems": 15,
      "default": [],
      "items": {"type": "string", "minLength": 1, "maxLength": 253}
    },
    "limit": {"type": "integer", "minimum": 1, "maximum": 12, "default": 10},
    "rerank_candidates": {"type": "integer", "minimum": 5, "maximum": 12, "default": 12}
  },
  "required": ["query"]
}`

const scrapeWebSchema = `{
  "type": "object",
  "properties": {
    "url": {"type": "string", "format": "uri"},
    "max_chars": {"type": "integer", "minimum": 1000, "maximum": 100000, "default": 20000}
  },
  "required": ["url"]
}`
