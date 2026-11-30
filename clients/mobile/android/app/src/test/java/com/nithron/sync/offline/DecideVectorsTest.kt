package com.nithron.sync.offline

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The vectors sync-core's engine is tested with (TestDecideVectors). */
class DecideVectorsTest {
    // Gradle runs unit tests in the module folder (clients/mobile/android/app).
    private val vectors = File("../../../sync-core/engine/testdata/decisions.json")

    // One flat object per case; org.json is only a stub in unit tests.
    private val case = Regex("""\{([^{}]*)\}""")
    private val field = Regex(""""(\w+)":\s*"([^"]*)"""")

    @Test
    fun `every shared vector gives the same decision as sync-core`() {
        val cases = case.findAll(vectors.readText()).map { m ->
            field.findAll(m.groupValues[1]).associate { it.groupValues[1] to it.groupValues[2] }
        }.filter { "want" in it }.toList()
        assertTrue("only ${cases.size} cases", cases.size >= 10)
        for (c in cases) {
            val got = decide(Sides(c.getValue("base_local"), c.getValue("base_remote"), c.getValue("local"), c.getValue("remote")))
            assertEquals(c.getValue("name"), c.getValue("want"), got.wire)
        }
    }
}
