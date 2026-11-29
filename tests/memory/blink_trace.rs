// Development-only example for the pinned model2vec-rs checkout with blink_trace.patch.
use anyhow::{Result, anyhow, ensure};
use model2vec_rs::model::StaticModel;
use safetensors::{Dtype, SafeTensors};
use serde::Deserialize;
use std::{env, fs, io, path::PathBuf};
use tokenizers::Tokenizer;

#[derive(Deserialize)]
struct Probes {
    tokenizer: String,
    normalize: bool,
    cases: Vec<(String, Option<usize>)>,
}

fn main() -> Result<()> {
    assert_eq!(char::UNICODE_VERSION, (18, 0, 0));
    let path = PathBuf::from(env::args_os().nth(1).expect("pass a local int8 bundle"));
    let probes: Probes = serde_json::from_reader(io::stdin().lock())?;

    // Python's encode constructs its backend from the serialized tokenizer
    // and arrays. Use the same LoadedTokenizer::from_tokenizer path here.
    let tokenizer = Tokenizer::from_bytes(probes.tokenizer).map_err(|e| anyhow!(e))?;
    let bytes = fs::read(path.join("model.safetensors"))?;
    let tensors = SafeTensors::deserialize(&bytes)?;
    let table = tensors.tensor("embeddings")?;
    ensure!(tensors.len() == 1 && table.dtype() == Dtype::I8 && table.shape().len() == 2);
    let values = table.data().iter().map(|&v| v as i8).collect();
    let model = StaticModel::from_owned_i8(
        tokenizer,
        values,
        table.shape()[0],
        table.shape()[1],
        probes.normalize,
        None,
        None,
    )?;
    let results: Vec<_> = probes.cases.into_iter()
        .map(|(text, limit)| model.clone().with_max_length(limit).encode_single_with_ids(&text))
        .collect();
    serde_json::to_writer(io::stdout().lock(), &results)?;
    Ok(())
}
