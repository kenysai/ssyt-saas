import { Box, Typography } from '@mui/material'
import { splitFences, splitInline } from '../examUtils'

// The text of a question: paragraphs, `inline code` and fenced code blocks, as React elements. The text was written by a
// model from a resume the candidate wrote, so it is never read as HTML (no markdown library, no raw HTML): a tag in it is
// shown as the characters it is made of.
export function ExamQuestionText({ text }: { text: string }) {
  return (
    <Box data-testid="exam-question-text" sx={{ minWidth: 0 }}>
      {splitFences(text).map((part, i) =>
        part.kind === 'code' ? (
          <Box
            key={i}
            component="pre"
            data-lang={part.lang}
            sx={{ m: 0, my: 1, p: 1.5, bgcolor: 'grey.100', borderRadius: 1, fontFamily: 'monospace', fontSize: 13, lineHeight: 1.6, overflow: 'auto', whiteSpace: 'pre', maxWidth: '100%' }}
          >
            <code>{part.text}</code>
          </Box>
        ) : (
          <Typography key={i} component="div" variant="body2" sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', '& + &': { mt: 0.5 } }}>
            {splitInline(part.text).map((s, j) =>
              s.code ? (
                <Box key={j} component="code" sx={{ px: 0.5, py: 0.125, bgcolor: 'grey.100', borderRadius: 0.5, fontFamily: 'monospace', fontSize: '0.92em' }}>{s.text}</Box>
              ) : (
                <span key={j}>{s.text}</span>
              ),
            )}
          </Typography>
        ),
      )}
    </Box>
  )
}
