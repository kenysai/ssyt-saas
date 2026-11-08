import { splitFences, splitInline } from '../examUtils'
import { Box, Text } from '@/ui'

// The text of a question: paragraphs, `inline code` and fenced code blocks, as React elements. The text was written by a
// model from a resume the candidate wrote, so it is never read as HTML (no markdown library, no raw HTML): a tag in it is
// shown as the characters it is made of.
export function ExamQuestionText({ text }: { text: string }) {
  const paragraphs = splitFences(text)
  return (
    <Box data-testid="exam-question-text" sx={{ minWidth: 0 }}>
      {paragraphs.map((part, i) =>
        part.kind === 'code' ? (
          <pre
            key={i}
            data-lang={part.lang}
            style={{
              margin: '8px 0',
              padding: 12,
              background: '#F4F4F5',
              borderRadius: 6,
              fontFamily: 'monospace',
              fontSize: 13,
              lineHeight: 1.6,
              overflow: 'auto',
              whiteSpace: 'pre',
              maxWidth: '100%',
            }}
          >
            <code>{part.text}</code>
          </pre>
        ) : (
          <Text
            key={i}
            component="div"
            variant="body2"
            sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', '& + &': { mt: 0.5 } }}
          >
            {splitInline(part.text).map((s, j) =>
              s.code ? (
                <code
                  key={j}
                  style={{
                    padding: '1px 4px',
                    background: '#F4F4F5',
                    borderRadius: 3,
                    fontFamily: 'monospace',
                    fontSize: '0.92em',
                  }}
                >
                  {s.text}
                </code>
              ) : (
                <span key={j}>{s.text}</span>
              ),
            )}
          </Text>
        ),
      )}
    </Box>
  )
}
